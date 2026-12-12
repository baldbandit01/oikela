//go:build !windows

// Command oikela exposes the controller bootstrap and provider inspection.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"oikela/internal/household"
	"oikela/internal/operatorpreview"
	"oikela/internal/photos"
	"oikela/internal/proxmox"
)

var householdRecovery func(context.Context, []string) error
var managedHost func(context.Context, []string) error

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "oikela:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "enroll":
			return runControllerEnrollment(ctx, args[1:])
		case "recover-household":
			if householdRecovery == nil {
				return fmt.Errorf("household recovery requires Linux")
			}
			return householdRecovery(ctx, args[1:])
		case "resident":
			return runResident(ctx, args[1:])
		case "managed-network-host":
			if managedHost == nil {
				return fmt.Errorf("managed network host commands require Linux")
			}
			return managedHost(ctx, args[1:])
		case "photos-bootstrap":
			return photos.Configure(args[1:], os.Stdin, os.Stdout)
		case "household-home":
			flags := flag.NewFlagSet("household-home", flag.ContinueOnError)
			config := flags.String("config", "", "private household home configuration")
			if err := flags.Parse(args[1:]); err != nil {
				return err
			}
			if flags.NArg() != 0 || *config == "" {
				return fmt.Errorf("household-home requires its private configuration")
			}
			return household.ServePortal(ctx, *config)
		case "preview":
			flags := flag.NewFlagSet("preview", flag.ContinueOnError)
			port := flags.Int("port", 18793, "loopback port")
			brand := flags.String("brand", "brand/dist", "approved brand asset directory")
			if err := flags.Parse(args[1:]); err != nil {
				return err
			}
			if flags.NArg() != 0 {
				return fmt.Errorf("unexpected preview arguments")
			}
			return operatorpreview.Serve(ctx, *port, *brand)
		case "install":
			return runInstaller(ctx, args[1:])
		case "install-host":
			return runInstallerHost(ctx, args[1:])
		case "bootstrap":
			return bootstrap(ctx, args[1:])
		case "provider":
			if len(args) > 1 {
				switch args[1] {
				case "install-job":
					if len(args) == 2 {
						return runProviderInstallJob(ctx)
					}
				case "inspect":
					return inspect(ctx, args[2:])
				case "workload":
					return workload(ctx, args[2:])
				case "rehearse":
					return rehearse(ctx, args[2:])
				}
			}
		}
	}
	return fmt.Errorf("usage: oikela enroll [flags] | oikela recover-household [flags] | oikela bootstrap [flags] | oikela provider inspect|rehearse|workload [flags] | oikela preview [flags] | oikela resident [flags] ACTION")
}

func printJSON(value any) error {
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(value)
}

func releaseDigest() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func bootstrap(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
	inventory := flags.String("inventory", "", "controller inventory JSON")
	snapshot := flags.String("snapshot", "", "fresh Proxmox snapshot JSON")
	key := flags.String("public-key", "", "enrolled operator public key file")
	revision := flags.String("revision", "", "full release Git revision")
	image := flags.String("image", "", "local reviewed Debian QCOW2 for apply")
	approve := flags.String("approve", "", "reviewed approval SHA-256")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *inventory == "" || *snapshot == "" || *key == "" || *revision == "" ||
		((*approve == "") != (*image == "")) {
		return fmt.Errorf("bootstrap requires --inventory, --snapshot, --public-key and --revision; apply also requires --approve and --image")
	}
	inventoryJSON, err := os.ReadFile(*inventory)
	if err != nil {
		return err
	}
	snapshotJSON, err := os.ReadFile(*snapshot)
	if err != nil {
		return err
	}
	publicKey, err := os.ReadFile(*key)
	if err != nil {
		return err
	}
	release, err := releaseDigest()
	if err != nil {
		return err
	}
	plan, err := proxmox.Review(ctx, inventoryJSON, snapshotJSON, publicKey, *revision, release, proxmox.Run)
	if err != nil {
		return err
	}
	if *approve == "" {
		return printJSON(plan)
	}
	node, err := os.Hostname()
	if err != nil {
		return err
	}
	if err := proxmox.Apply(ctx, plan, *approve, strings.SplitN(node, ".", 2)[0], *image, publicKey, proxmox.Run); err != nil {
		return err
	}
	fmt.Printf("Controller VM %d created and stopped. Review Cloud-Init before first boot.\n", plan.ID)
	return nil
}

func inspect(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("provider inspect", flag.ContinueOnError)
	origin := flags.String("url", "", "Proxmox HTTPS origin")
	node := flags.String("node", "", "target Proxmox node")
	claims := flags.String("claims", "", "operator network and capacity claims JSON")
	caFile := flags.String("ca-file", "", "optional Proxmox CA certificate")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *origin == "" || *node == "" || *claims == "" {
		return fmt.Errorf("provider inspect requires --url, --node and --claims; supply the audit token on stdin")
	}
	claimsJSON, err := os.ReadFile(*claims)
	if err != nil {
		return err
	}
	reader, err := providerClient(*origin, *caFile)
	if err != nil {
		return err
	}
	snapshot, err := reader.Inspect(ctx, *node, claimsJSON)
	if err != nil {
		return err
	}
	return printJSON(snapshot)
}

func providerClient(origin, caFile string) (*proxmox.Reader, error) {
	var ca []byte
	if caFile != "" {
		var err error
		ca, err = os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
	}
	token, err := io.ReadAll(io.LimitReader(os.Stdin, 8193))
	if err != nil || len(token) > 8192 {
		return nil, fmt.Errorf("could not read Proxmox token from stdin")
	}
	return proxmox.NewReader(origin, strings.TrimSpace(string(token)), ca)
}

func rehearse(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("provider rehearse", flag.ContinueOnError)
	var plan proxmox.RehearsalPlan
	flags.StringVar(&plan.Origin, "url", "", "bare Proxmox HTTPS origin")
	flags.StringVar(&plan.Node, "node", "", "target Proxmox node")
	flags.IntVar(&plan.VMID, "vmid", 0, "reserved disposable VM ID")
	flags.StringVar(&plan.Pool, "pool", "", "optional existing pool for disposable workloads")
	flags.StringVar(&plan.Bridge, "bridge", "", "existing approved guest network")
	approval := flags.String("approve", "", "reviewed digest; supply the scoped provisioning token on stdin")
	caFile := flags.String("ca-file", "", "optional Proxmox CA certificate")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected rehearsal arguments")
	}
	form, digest, err := plan.Review()
	if err != nil {
		return err
	}
	if *approval == "" {
		return printJSON(struct {
			Plan       proxmox.RehearsalPlan `json:"target"`
			CreateForm any                   `json:"create_form"`
			Approval   string                `json:"approval_sha256"`
		}{plan, form, digest})
	}
	if *approval != digest {
		return fmt.Errorf("provisioning approval does not match reviewed plan")
	}
	client, err := providerClient(plan.Origin, *caFile)
	if err != nil {
		return err
	}
	task, err := client.CreateRehearsal(ctx, plan, *approval)
	if err != nil {
		return fmt.Errorf("VM %d (provider task %q): %w", plan.VMID, task, err)
	}
	return printJSON(map[string]any{"vmid": plan.VMID, "task": task, "status": "verified stopped"})
}

func workload(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("provider workload", flag.ContinueOnError)
	file := flags.String("plan", "", "reviewed workload profile JSON")
	approval := flags.String("approve", "", "reviewed approval digest")
	startStopped := flags.Bool("start-stopped", false, "start a reconciled stopped guest under its reviewed plan")
	verifyStopped := flags.Bool("verify-stopped", false, "read and verify an existing stopped guest; requires approval digest")
	caFile := flags.String("ca-file", "", "optional Proxmox CA certificate")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *file == "" || flags.NArg() != 0 || (*verifyStopped && *startStopped) {
		return fmt.Errorf("provide --plan FILE")
	}
	input, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer input.Close()
	var plan proxmox.WorkloadPlan
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("unexpected additional plan input")
	}
	review, err := plan.Review()
	if err != nil {
		return err
	}
	if *approval == "" {
		if *verifyStopped || *startStopped {
			return fmt.Errorf("recovery requires --approve")
		}
		return printJSON(review)
	}
	if *approval != review.Digest {
		return fmt.Errorf("workload approval mismatch")
	}
	client, err := providerClient(plan.Origin, *caFile)
	if err != nil {
		return err
	}
	if *verifyStopped {
		if err := client.VerifyStoppedWorkload(ctx, plan, *approval); err != nil {
			return fmt.Errorf("target %d: %w", plan.VMID, err)
		}
		return printJSON(map[string]any{"vmid": plan.VMID, "status": "verified stopped"})
	}
	var task string
	if *startStopped {
		task, err = client.StartStoppedWorkload(ctx, plan, *approval)
	} else {
		task, err = client.ProvisionWorkload(ctx, plan, *approval)
	}
	if err != nil {
		return fmt.Errorf("target %d, task %q: %w", plan.VMID, task, err)
	}
	status := "verified stopped"
	if plan.Boot {
		status = "provider reports running"
	}
	return printJSON(map[string]any{"vmid": plan.VMID, "task": task, "status": status})
}
