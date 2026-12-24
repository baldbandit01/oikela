package managedhome

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

type DebianHostIdentity struct {
	MachineID, OSID, VersionID, Architecture, Kernel string
}

// DebianPackageAgent is the local, privileged package boundary. Implementers
// must run simulation and install against the same configured Debian catalog.
type DebianPackageAgent interface {
	Identity(context.Context) (DebianHostIdentity, error)
	Simulate(context.Context, []string) ([]byte, error)
	Installed(context.Context, string) (string, bool, error)
	Install(context.Context, []string) error
}

type DurableOperationRecord struct {
	Digest, Phase string
	Allocation    string `json:",omitempty"`
}

// DurableOperationStore must serialize operations and durably save the record
// before an effect starts. A missing record returns os.ErrNotExist.
type DurableOperationStore interface {
	Lock() (func(), error)
	Load() (DurableOperationRecord, error)
	Save(DurableOperationRecord) error
}

type DebianPackageRecord = DurableOperationRecord
type DebianPackageStore = DurableOperationStore

// ApplyDebianPackagePlan installs only the reviewed package versions. It
// safely recognizes a completed operation after a lost response. An
// interrupted dpkg database that cannot be simulated is left untouched for
// explicit diagnosis; this is not full interruption qualification.
func ApplyDebianPackagePlan(ctx context.Context, plan DebianPackagePlan, approval string, agent DebianPackageAgent, store DebianPackageStore) error {
	if err := verifyDebianPackagePlan(plan, approval); err != nil {
		return err
	}
	identity, err := agent.Identity(ctx)
	if err != nil {
		return err
	}
	if identity != (DebianHostIdentity{plan.MachineID, plan.OSID, plan.VersionID, plan.Architecture, plan.Kernel}) {
		return fmt.Errorf("the reviewed Debian host identity changed")
	}
	unlock, err := store.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	record, err := store.Load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		if record.Digest != plan.Digest || record.Allocation != "" ||
			(record.Phase != "applying" && record.Phase != "done") {
			return fmt.Errorf("another or uncertain package operation is recorded")
		}
		if record.Phase == "done" {
			return verifyDebianInstalled(ctx, plan, agent)
		}
	} else {
		initial, err := agent.Simulate(ctx, plan.Requested)
		if err != nil {
			return fmt.Errorf("package transaction could not be refreshed: %w", err)
		}
		current, err := ReviewDebianPackageInstall(plan.Role, plan.MachineID, plan.OSID, plan.VersionID, plan.Architecture, plan.Kernel, initial)
		if err != nil || current.Digest != plan.Digest {
			return fmt.Errorf("the package transaction changed; review it again")
		}
		if err := store.Save(DebianPackageRecord{Digest: plan.Digest, Phase: "applying"}); err != nil {
			return err
		}
	}
	specs := make([]string, 0, len(plan.Install))
	wanted := make(map[string]string, len(plan.Install))
	for _, item := range plan.Install {
		specs = append(specs, item.Name+"="+item.Version)
		wanted[item.Name] = item.Version
	}
	// On retry, installed packages may disappear from apt's Inst list. Every
	// proposed remaining change must still be in the original reviewed set.
	simulation, err := agent.Simulate(ctx, specs)
	if err != nil {
		return fmt.Errorf("remaining package transaction could not be verified: %w", err)
	}
	remaining, err := parseDebianPackageChanges(simulation, false, wanted)
	if err != nil {
		return err
	}
	remainingNames := map[string]bool{}
	for _, item := range remaining {
		if wanted[item.Name] != item.Version {
			return fmt.Errorf("the remaining package transaction changed")
		}
		remainingNames[item.Name] = true
	}
	for _, item := range plan.Install {
		version, installed, err := agent.Installed(ctx, item.Name)
		if err != nil || (installed && version != item.Version) || (!installed && !remainingNames[item.Name]) {
			return fmt.Errorf("package state no longer matches the reviewed operation")
		}
	}
	if len(remaining) > 0 {
		if err := agent.Install(ctx, specs); err != nil {
			return fmt.Errorf("package installation stopped; retry the same reviewed operation: %w", err)
		}
	}
	if err := verifyDebianInstalled(ctx, plan, agent); err != nil {
		return err
	}
	return store.Save(DebianPackageRecord{Digest: plan.Digest, Phase: "done"})
}

func verifyDebianInstalled(ctx context.Context, plan DebianPackagePlan, agent DebianPackageAgent) error {
	for _, item := range plan.Install {
		version, installed, err := agent.Installed(ctx, item.Name)
		if err != nil || !installed || version != item.Version {
			return fmt.Errorf("a reviewed platform package is not installed at its expected version")
		}
	}
	return nil
}

func verifyDebianPackagePlan(plan DebianPackagePlan, approval string) error {
	if approval == "" || approval != plan.Digest || plan.MachineID == "" || plan.OSID != "debian" ||
		plan.VersionID != "13" || plan.Architecture != "x86_64" || len(plan.Install) == 0 {
		return fmt.Errorf("a reviewed package plan and exact approval are required")
	}
	required, err := DebianRequiredPackages(plan.Role, plan.Kernel)
	if err != nil || len(required) != len(plan.Requested) {
		return fmt.Errorf("the package role or kernel changed")
	}
	for index, name := range required {
		if plan.Requested[index] != name {
			return fmt.Errorf("the requested platform packages changed")
		}
	}
	seen := map[string]bool{}
	for _, item := range plan.Install {
		if !debianPackageSpec.MatchString(item.Name) || !debianPackageSpec.MatchString(item.Version) || seen[item.Name] {
			return fmt.Errorf("the reviewed package list is invalid")
		}
		seen[item.Name] = true
	}
	for _, name := range required {
		if !seen[name] {
			return fmt.Errorf("a required platform package is absent")
		}
	}
	digest := plan.Digest
	plan.Digest = ""
	canonical, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(canonical)
	if digest != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("the package plan changed after review")
	}
	return nil
}
