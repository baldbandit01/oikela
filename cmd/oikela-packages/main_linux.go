//go:build linux

// Command oikela-packages previews and applies the Debian package stage of
// host preparation. It does not initialize disks or configure services.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"oikela/internal/managedhome"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "oikela-packages:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: oikela-packages preview --role compute-platform|compute|compute-storage|compute-network|storage | apply --plan-file FILE --approve DIGEST | status --plan-file FILE")
	}
	agent := managedhome.LocalDebianPackageAgent{}
	switch args[0] {
	case "preview":
		flags := flag.NewFlagSet("preview", flag.ContinueOnError)
		role := flags.String("role", "", "compute-platform for a fresh compute host, legacy compute stages or storage")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return fmt.Errorf("unexpected preview arguments")
		}
		identity, err := agent.Identity(ctx)
		if err != nil {
			return err
		}
		requested, err := managedhome.DebianRequiredPackages(*role, identity.Kernel)
		if err != nil {
			return err
		}
		simulation, err := agent.Simulate(ctx, requested)
		if err != nil {
			return fmt.Errorf("package transaction could not be simulated: %w", err)
		}
		plan, err := managedhome.ReviewDebianPackageInstall(*role, identity.MachineID, identity.OSID, identity.VersionID, identity.Architecture, identity.Kernel, simulation)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(plan)
	case "apply":
		flags := flag.NewFlagSet("apply", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "private reviewed package plan")
		approval := flags.String("approve", "", "exact reviewed plan digest")
		stateDir := flags.String("state-dir", "", "private durable operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *approval == "" {
			return fmt.Errorf("apply requires a private plan file and its exact reviewed digest")
		}
		stateDirGiven := false
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "state-dir" {
				stateDirGiven = true
			}
		})
		if stateDirGiven && *stateDir == "" {
			return fmt.Errorf("an explicitly selected operation directory cannot be empty")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("package apply requires scoped administrator access before recording intent")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.DebianPackagePlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("package plan could not be read: %w", err)
		}
		store := &managedhome.FileDebianPackageStore{Dir: packageStateDir(plan.Role, stateDirGiven, *stateDir)}
		return managedhome.ApplyDebianPackagePlan(ctx, plan, *approval, agent, store)
	case "status":
		flags := flag.NewFlagSet("status", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "original private reviewed package plan")
		stateDir := flags.String("state-dir", "", "existing private durable operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" {
			return fmt.Errorf("package status requires the original reviewed plan")
		}
		stateDirGiven := false
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "state-dir" {
				stateDirGiven = true
			}
		})
		if stateDirGiven && *stateDir == "" {
			return fmt.Errorf("an explicitly selected operation directory cannot be empty")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("package status requires scoped administrator access to the original root-owned journal")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.DebianPackagePlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("package plan could not be read: %w", err)
		}
		status, err := managedhome.ObserveCompletedDebianPackageStage(ctx, plan, agent,
			&managedhome.FileDebianPackageStore{Dir: packageStateDir(plan.Role, stateDirGiven, *stateDir)})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	default:
		return fmt.Errorf("usage: oikela-packages preview --role compute-platform|compute|compute-storage|compute-network|storage | apply --plan-file FILE --approve DIGEST | status --plan-file FILE")
	}
}

func packageStateDir(role string, specified bool, selected string) string {
	if specified {
		return selected
	}
	if role == "compute-platform" {
		return "/var/lib/oikela/compute-platform-packages"
	}
	if role == "compute-storage" {
		return "/var/lib/oikela/compute-storage-packages"
	}
	if role == "compute-network" {
		return "/var/lib/oikela/compute-network-packages"
	}
	return "/var/lib/oikela/host-packages"
}
