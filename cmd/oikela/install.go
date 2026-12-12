//go:build !windows && oikela_lab

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/proxmox"
)

type installEvent struct {
	Review *proxmox.WorkloadReview `json:"review,omitempty"`
	Ready  *installAccess          `json:"ready,omitempty"`
	Done   bool                    `json:"done,omitempty"`
}

type installAccess struct {
	Plan    proxmox.WorkloadPlan
	HostKey string
}

func sshCommand(ctx context.Context, target string, remote ...string) *exec.Cmd {
	quoted := make([]string, len(remote))
	for i, value := range remote {
		quoted[i] = shellQuote(value)
	}
	return exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes", "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes",
		"--", target, strings.Join(quoted, " "))
}

func mutuallyExclusive(modes ...bool) bool {
	count := 0
	for _, enabled := range modes {
		if enabled {
			count++
		}
	}
	return count > 1
}

func runInstaller(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	host := flags.String("host", "", "trusted Proxmox root SSH alias")
	config := flags.String("config", "", "absolute site profile path on Proxmox")
	identity := flags.String("identity", "", "operator private-key path on this workstation")
	jump := flags.String("jump", "", "optional trusted SSH jump alias for guest access")
	recoverStopped := flags.Bool("recover-stopped", false, "resume boot after independently reconciling prior provider tasks")
	recoverAbsent := flags.Bool("recover-absent", false, "retry create after independently reconciling an absent guest and prior tasks")
	recoverRunning := flags.Bool("recover-running", false, "verify an independently reconciled running guest without provisioning writes")
	recoveredKey := flags.String("recovered-host-key", "", "absolute Proxmox-side path to VM public host key obtained through the trusted guest console")
	cleanup := flags.Bool("cleanup", false, "revoke confirmed enrollment and remove confirmed staging after reconciling provider tasks")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || !sshTarget.MatchString(*host) || !filepath.IsAbs(*config) ||
		(*identity == "" && !*cleanup) || (*jump != "" && !sshTarget.MatchString(*jump)) ||
		mutuallyExclusive(*recoverStopped, *recoverRunning, *recoverAbsent, *cleanup) ||
		(*recoveredKey != "" && (!*recoverRunning || !filepath.IsAbs(*recoveredKey))) {
		return fmt.Errorf("provide --host SSH_ALIAS --config ABSOLUTE_HOST_PATH and --identity WORKSTATION_KEY")
	}
	remote := []string{"/usr/local/bin/oikela", "install-host", "--config", *config}
	if *recoverStopped {
		remote = append(remote, "--recover-stopped")
	}
	if *recoverAbsent {
		remote = append(remote, "--recover-absent")
	}
	if *recoverRunning {
		remote = append(remote, "--recover-running")
	}
	if *recoveredKey != "" {
		remote = append(remote, "--recovered-host-key", *recoveredKey)
	}
	if *cleanup {
		remote = append(remote, "--cleanup")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := sshCommand(ctx, *host, remote...)
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	err = guideInstall(ctx, output, input, bufio.NewReader(os.Stdin), *identity, *jump)
	input.Close()
	if err != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if err != nil {
		return err
	}
	return waitErr
}

func guideInstall(ctx context.Context, output io.Reader, input io.Writer, terminal *bufio.Reader, identity, jump string) error {
	decoder := json.NewDecoder(output)
	var reviewed *proxmox.WorkloadReview
	for {
		var event installEvent
		if err := decoder.Decode(&event); err != nil {
			return fmt.Errorf("installer host stopped before completion: %w", err)
		}
		switch {
		case event.Review != nil:
			check, err := event.Review.Plan.Review()
			if err != nil || reviewed != nil || check.Digest != event.Review.Digest ||
				check.Create.Encode() != event.Review.Create.Encode() || check.ImageVolume != event.Review.ImageVolume {
				return fmt.Errorf("invalid installer host review")
			}
			reviewed = event.Review
			if err := printJSON(event.Review); err != nil {
				return err
			}
			fmt.Fprint(os.Stderr, "Type the reviewed SHA-256 digest to proceed: ")
			answer, err := terminal.ReadString('\n')
			if err != nil || strings.TrimSpace(answer) != event.Review.Digest {
				return fmt.Errorf("installation was not approved")
			}
			if _, err := fmt.Fprintln(input, event.Review.Digest); err != nil {
				return err
			}
		case event.Ready != nil:
			if reviewed == nil || event.Ready.Plan != reviewed.Plan {
				return fmt.Errorf("guest readiness target differs from the reviewed plan")
			}
			if err := verifyInstallAccess(ctx, *event.Ready, identity, jump); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "Guest %d (%s) is ready at %s. Workstation SSH and sudo verified for %s.\n",
				event.Ready.Plan.VMID, event.Ready.Plan.Name, event.Ready.Plan.Address, event.Ready.Plan.Operator)
			if _, err := fmt.Fprintln(input, "verified"); err != nil {
				return err
			}
		case event.Done:
			if reviewed == nil {
				return fmt.Errorf("installer completed without a review")
			}
			fmt.Fprintln(os.Stderr, "Installer operation complete.")
			return nil
		default:
			return fmt.Errorf("unexpected installer host event")
		}
	}
}

func verifyInstallAccess(ctx context.Context, access installAccess, identity, jump string) error {
	p := access.Plan
	key, err := parseInstallHostKey(access.HostKey)
	if err != nil {
		return err
	}
	if _, err := p.Review(); err != nil {
		return err
	}
	address, _ := netip.ParsePrefix(p.Address)
	ip := address.Addr().String()
	known, err := os.CreateTemp("", "oikela-known-hosts-")
	if err != nil {
		return err
	}
	defer os.Remove(known.Name())
	_, err = fmt.Fprintln(known, ip, key)
	closeErr := known.Close()
	if err != nil || closeErr != nil {
		return fmt.Errorf("write guest host key")
	}
	args := []string{"-F", "/dev/null", "-T", "-i", identity, "-o", "IdentitiesOnly=yes",
		"-o", "PasswordAuthentication=no", "-o", "KbdInteractiveAuthentication=no", "-o", "ConnectTimeout=5", "-o", "StrictHostKeyChecking=yes",
		"-o", "GlobalKnownHostsFile=/dev/null", "-o", "UserKnownHostsFile=" + known.Name()}
	if jump != "" {
		args = append(args, "-o", "ProxyCommand=ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ForwardAgent=no -W %h:%p -- "+jump)
	}
	// Assert the persistent guest configuration via the normal first boot,
	// including the selected operator's real workstation key and sudo.
	command := ". /etc/os-release; test \"$ID:$VERSION_ID\" = debian:13; " +
		"test \"$(hostname)\" = " + shellQuote(p.Name) + "; " +
		"test \"$(id -un)\" = " + shellQuote(p.Operator) + "; sudo -n true; " +
		"ip -4 -o addr show scope global | awk '{print $4}' | grep -Fxq " + shellQuote(p.Address) + "; " +
		"ip -4 route show default | awk '{print $3}' | grep -Fxq " + shellQuote(p.Gateway) + "; " +
		"! ip -4 -o addr show scope global | grep -qw dynamic"
	if p.Kind == "qemu" {
		command = proxmox.CloudInitStatus + "; " + command
	}
	command = "set -eu; " + command
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	args = append(args, "--", p.Operator+"@"+ip, command)
	for {
		cmd := exec.CommandContext(ctx, "ssh", args...)
		out, err := cmd.Output()
		if err == nil {
			if p.Kind == "qemu" {
				return proxmox.VerifyCloudInit(out)
			}
			return nil
		}
		diagnostic := ""
		if failure, ok := err.(*exec.ExitError); ok {
			diagnostic = string(failure.Stderr)
		}
		transient := strings.Contains(diagnostic, "Connection refused") || strings.Contains(diagnostic, "Connection timed out") ||
			strings.Contains(diagnostic, "No route to host") || strings.Contains(diagnostic, "Connection reset")
		if !transient {
			return fmt.Errorf("workstation guest verification failed: %w: %s", err, strings.TrimSpace(diagnostic))
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("workstation guest verification: %w", ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}
