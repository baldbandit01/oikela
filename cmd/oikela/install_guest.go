//go:build !windows && oikela_lab

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/proxmox"
)

type providerInstallJob struct {
	Plan     proxmox.WorkloadPlan
	Approval string
	Token    string
	CAFile   string
	Mode     string
}

func runProviderInstallJob(ctx context.Context) error {
	var job providerInstallJob
	const maxJobBytes = 32 << 10
	reader := &io.LimitedReader{R: os.Stdin, N: maxJobBytes + 1}
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&job); err != nil {
		return fmt.Errorf("invalid controller installer job")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF || reader.N == 0 {
		return fmt.Errorf("unexpected or oversized controller installer job input")
	}
	var ca []byte
	if job.CAFile != "" {
		var err error
		ca, err = os.ReadFile(job.CAFile)
		if err != nil {
			return err
		}
	}
	client, err := proxmox.NewReader(job.Plan.Origin, job.Token, ca)
	if err != nil {
		return err
	}
	var task string
	switch job.Mode {
	case "running":
		err = client.VerifyRunningWorkload(ctx, job.Plan, job.Approval)
	case "stopped":
		task, err = client.StartStoppedWorkload(ctx, job.Plan, job.Approval)
	case "create":
		task, err = client.ProvisionWorkload(ctx, job.Plan, job.Approval)
	default:
		return fmt.Errorf("invalid controller installer mode")
	}
	if err != nil {
		return fmt.Errorf("guest %d, provider task %q: %w", job.Plan.VMID, task, err)
	}
	return printJSON(map[string]any{"vmid": job.Plan.VMID, "task": task})
}

func (h hostInstaller) provision(ctx context.Context, record installRecord, digest, token, job, mode string) error {
	p := record.Plan
	request, err := json.Marshal(providerInstallJob{p, digest, token, record.Site.ControllerCA, mode})
	if err != nil {
		return err
	}
	var capture *exec.Cmd
	var captured, diagnostics bytes.Buffer
	captureCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if p.Kind == "qemu" && mode != "running" {
		path := fmt.Sprintf("/var/run/qemu-server/%d.serial0", p.VMID)
		capture = exec.CommandContext(captureCtx, "perl", filepath.Join(h.helpers, "capture-controller-host-key.pl"), path, "900")
		capture.Stdout, capture.Stderr = &captured, &diagnostics
		if err := capture.Start(); err != nil {
			return err
		}
	}
	waitCapture := func() error {
		err := capture.Wait()
		if diagnostics.Len() != 0 {
			fmt.Fprint(h.log, diagnostics.String())
		}
		return err
	}
	command := sshCommand(ctx, record.Site.Controller, "/usr/local/bin/oikela", "provider", "install-job")
	command.Stdin = bytes.NewReader(request)
	command.Stdout, command.Stderr = h.log, h.log
	if err := command.Run(); err != nil {
		cancel()
		if capture != nil {
			_ = waitCapture()
			if key, keyErr := parseInstallHostKey(captured.String()); keyErr == nil {
				if saveErr := saveInstallFile(filepath.Join(job, "host-key"), []byte(key)); saveErr != nil {
					fmt.Fprintln(h.log, saveErr)
				}
			}
		}
		return fmt.Errorf("controller provisioning interrupted; inspect the target and tasks before another write: %w", err)
	}
	if capture != nil {
		if err := waitCapture(); err != nil {
			return fmt.Errorf("VM host key capture failed; recover the public key through the trusted console: %w", err)
		}
		key, err := parseInstallHostKey(captured.String())
		if err != nil {
			return err
		}
		return saveInstallFile(filepath.Join(job, "host-key"), []byte(key))
	}
	return nil
}

func parseInstallHostKey(raw string) (string, error) {
	fields := strings.Fields(raw)
	if len(fields) >= 2 && fields[0] == "ssh-ed25519" {
		key, err := base64.StdEncoding.DecodeString(fields[1])
		if err == nil && len(key) == 51 && string(key[:19]) == "\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20" {
			return strings.Join(fields[:2], " "), nil
		}
	}
	return "", fmt.Errorf("invalid guest Ed25519 public host key")
}

func (h hostInstaller) guestKey(ctx context.Context, p proxmox.WorkloadPlan, job string) (string, error) {
	if p.Kind == "qemu" {
		raw, err := os.ReadFile(filepath.Join(job, "host-key"))
		if err != nil {
			return "", err
		}
		return parseInstallHostKey(string(raw))
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	_, err := h.command(ctx, "pct", "exec", fmt.Sprint(p.VMID), "--", "sh", "-ceu", lxcInstallOperator,
		"oikela-operator", p.Operator, p.PublicKey)
	if err != nil {
		return "", err
	}
	raw, err := h.command(ctx, "pct", "exec", fmt.Sprint(p.VMID), "--", "cat", "/etc/ssh/ssh_host_ed25519_key.pub")
	if err != nil {
		return "", err
	}
	return parseInstallHostKey(string(raw))
}

const lxcInstallOperator = `
operator=$1
key=$2
. /etc/os-release
test "$ID:$VERSION_ID" = debian:13
export DEBIAN_FRONTEND=noninteractive
if ! command -v sudo >/dev/null || ! test -x /usr/sbin/sshd; then
    apt-get update
    apt-get install -y --no-install-recommends sudo openssh-server
fi
if ! getent passwd "$operator" >/dev/null; then
    useradd --create-home --user-group --shell /bin/bash "$operator"
fi
home=$(getent passwd "$operator" | cut -d: -f6)
uid=$(id -u "$operator")
test "$uid" -ge 1000 && test "$uid" -lt 60000
test "$home" = "/home/$operator"
install -d -m 700 -o "$operator" -g "$operator" "$home/.ssh"
keyfile=$(mktemp "$home/.ssh/.authorized-keys.XXXXXX")
printf '%s\n' "$key" > "$keyfile"
chown "$operator:$operator" "$keyfile"
mv -fT "$keyfile" "$home/.ssh/authorized_keys"
rule=$(mktemp /etc/sudoers.d/.oikela.XXXXXX)
printf '%s ALL=(ALL:ALL) NOPASSWD: ALL\n' "$operator" > "$rule"
chmod 0440 "$rule"
visudo -cf "$rule"
mv -fT "$rule" /etc/sudoers.d/70-oikela-operator
printf '%s\n' 'PermitRootLogin no' 'PasswordAuthentication no' 'KbdInteractiveAuthentication no' > /etc/ssh/sshd_config.d/00-oikela-operator.conf
install -d -m 0755 /run/sshd
ssh-keygen -A
/usr/sbin/sshd -t
effective=$(/usr/sbin/sshd -T -C "user=root,host=localhost,addr=127.0.0.1")
printf '%s\n' "$effective" | grep -Fx 'permitrootlogin no'
printf '%s\n' "$effective" | grep -Fx 'passwordauthentication no'
printf '%s\n' "$effective" | grep -Fx 'kbdinteractiveauthentication no'
systemctl enable --now ssh
systemctl reload ssh
runuser -u "$operator" -- sudo -n true
`
