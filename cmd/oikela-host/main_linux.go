//go:build linux

// Command oikela-host is the native host preparation helper. Its current
// observe and review actions are read-only. Apply actions require an exact
// reviewed plan and create only their selected host resource.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"oikela/internal/managedhome"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "oikela-host:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 1 && args[0] == "observe" {
		host, err := managedhome.ObserveLocalFreshHost(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(host)
	}
	if len(args) == 1 && args[0] == "storage-observe" {
		observation, err := managedhome.ObserveLocalStorageMirror(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(observation)
	}
	if len(args) > 0 && args[0] == "storage-capacity-observe" {
		flags := flag.NewFlagSet("storage-capacity-observe", flag.ContinueOnError)
		planFile := flags.String("mirror-plan", "", "original private mirror plan")
		stateDir := flags.String("mirror-state-dir", "/var/lib/oikela/storage-mirror", "completed mirror operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *stateDir == "" {
			return fmt.Errorf("storage capacity observation needs the original mirror plan and operation directory")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.StorageMirrorPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("mirror plan could not be read: %w", err)
		}
		capacity, err := managedhome.ObserveEmptyStorageCapacity(ctx, plan, managedhome.LocalStorageMirrorAgent{},
			&managedhome.FileDurableOperationStore{Dir: *stateDir})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(capacity)
	}
	if len(args) == 1 && args[0] == "compute-pool-observe" {
		observation, err := managedhome.ObserveLocalComputePool(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(observation)
	}
	if len(args) > 0 && args[0] == "compute-capacity-observe" {
		flags := flag.NewFlagSet("compute-capacity-observe", flag.ContinueOnError)
		planFile := flags.String("pool-plan", "", "original private compute pool plan")
		stateDir := flags.String("pool-state-dir", "/var/lib/oikela/compute-pool", "completed compute pool operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *stateDir == "" {
			return fmt.Errorf("compute capacity observation needs the original pool plan and operation directory")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.ComputePoolPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("compute pool plan could not be read: %w", err)
		}
		capacity, err := managedhome.ObserveEmptyComputeCapacity(ctx, plan, managedhome.LocalComputeCapacityAgent{},
			&managedhome.FileDurableOperationStore{Dir: *stateDir})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(capacity)
	}
	if len(args) > 0 && args[0] == "compute-preparation-status" {
		flags := flag.NewFlagSet("compute-preparation-status", flag.ContinueOnError)
		packageFile := flags.String("package-plan", "", "original private combined compute package plan")
		poolFile := flags.String("pool-plan", "", "original private compute pool plan")
		packageDir := flags.String("package-state-dir", "/var/lib/oikela/compute-platform-packages", "completed package operation directory")
		poolDir := flags.String("pool-state-dir", "/var/lib/oikela/compute-pool", "completed pool operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *packageFile == "" || *poolFile == "" || *packageDir == "" || *poolDir == "" {
			return fmt.Errorf("compute preparation status needs both original plans and nonempty operation directories")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("compute preparation status requires scoped administrator access")
		}
		packageData, err := os.ReadFile(*packageFile)
		if err != nil {
			return err
		}
		poolData, err := os.ReadFile(*poolFile)
		if err != nil {
			return err
		}
		var packages managedhome.DebianPackagePlan
		var pool managedhome.ComputePoolPlan
		if err := json.Unmarshal(packageData, &packages); err != nil {
			return fmt.Errorf("package plan could not be read: %w", err)
		}
		if err := json.Unmarshal(poolData, &pool); err != nil {
			return fmt.Errorf("pool plan could not be read: %w", err)
		}
		status, err := managedhome.ObservePreparedComputeCheckpoint(ctx, packages, pool,
			managedhome.LocalDebianPackageAgent{}, managedhome.LocalComputeCapacityAgent{},
			&managedhome.FileDurableOperationStore{Dir: *packageDir},
			&managedhome.FileDurableOperationStore{Dir: *poolDir})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	}
	if len(args) > 0 && args[0] == "empty-platform-status" {
		flags := flag.NewFlagSet("empty-platform-status", flag.ContinueOnError)
		packageFile := flags.String("package-plan", "", "original private combined compute package plan")
		poolFile := flags.String("pool-plan", "", "original private compute pool plan")
		isolationFile := flags.String("isolation-plan", "", "original private network isolation plan")
		packageDir := flags.String("package-state-dir", "/var/lib/oikela/compute-platform-packages", "completed package operation directory")
		poolDir := flags.String("pool-state-dir", "/var/lib/oikela/compute-pool", "completed pool operation directory")
		creationDir := flags.String("network-state-dir", "/var/lib/oikela/managed-network", "completed bridge creation operation directory")
		isolationDir := flags.String("isolation-state-dir", "/var/lib/oikela/network-isolation", "completed routing isolation operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *packageFile == "" || *poolFile == "" || *isolationFile == "" ||
			*packageDir == "" || *poolDir == "" || *creationDir == "" || *isolationDir == "" {
			return fmt.Errorf("empty platform status needs three original plans and four nonempty operation directories")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("empty platform status requires scoped administrator access")
		}
		var packages managedhome.DebianPackagePlan
		var pool managedhome.ComputePoolPlan
		var network managedhome.ManagedNetworkIsolationPlan
		if err := readStrictPlan(*packageFile, &packages); err != nil {
			return fmt.Errorf("package plan could not be read: %w", err)
		}
		if err := readStrictPlan(*poolFile, &pool); err != nil {
			return fmt.Errorf("pool plan could not be read: %w", err)
		}
		if err := readStrictPlan(*isolationFile, &network); err != nil {
			return fmt.Errorf("isolation plan could not be read: %w", err)
		}
		status, err := managedhome.ObserveEmptyPlatformCheckpoint(ctx, packages, pool, network,
			managedhome.LocalDebianPackageAgent{}, managedhome.LocalComputeCapacityAgent{}, managedhome.LocalManagedNetworkAgent{},
			&managedhome.FileDurableOperationStore{Dir: *packageDir},
			&managedhome.FileDurableOperationStore{Dir: *poolDir},
			&managedhome.FileDurableOperationStore{Dir: *creationDir},
			&managedhome.FileDurableOperationStore{Dir: *isolationDir})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	}
	if len(args) == 1 && args[0] == "compute-driver-refresh-review" {
		before, err := managedhome.ObserveLocalComputePool(ctx)
		if err != nil {
			return err
		}
		plan, err := managedhome.ReviewComputeDriverRefresh(before)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(plan)
	}
	if len(args) > 0 && args[0] == "compute-driver-refresh-apply" {
		flags := flag.NewFlagSet("compute-driver-refresh-apply", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "private reviewed Incus driver refresh plan")
		approval := flags.String("approve", "", "exact reviewed plan digest")
		stateDir := flags.String("state-dir", "/var/lib/oikela/compute-driver-refresh", "private durable operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *approval == "" || *stateDir == "" {
			return fmt.Errorf("compute driver refresh requires a private plan, exact approval and operation directory")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("compute driver refresh requires scoped administrator access")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.ComputeDriverRefreshPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("driver refresh plan could not be read: %w", err)
		}
		return managedhome.ApplyComputeDriverRefresh(ctx, plan, *approval, managedhome.LocalComputeDriverRefreshAgent{},
			&managedhome.FileDurableOperationStore{Dir: *stateDir})
	}
	if len(args) == 1 && args[0] == "network-observe" {
		observation, err := managedhome.ObserveLocalManagedNetwork(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(observation)
	}
	if len(args) > 0 && args[0] == "network-review" {
		flags := flag.NewFlagSet("network-review", flag.ContinueOnError)
		observationFile := flags.String("observation", "", "private network observation")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *observationFile == "" {
			return fmt.Errorf("network review needs a private observation")
		}
		data, err := os.ReadFile(*observationFile)
		if err != nil {
			return err
		}
		var observation managedhome.ManagedNetworkObservation
		if err := json.Unmarshal(data, &observation); err != nil {
			return fmt.Errorf("network observation could not be read: %w", err)
		}
		plan, err := managedhome.ReviewManagedNetwork(observation)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(plan)
	}
	if len(args) > 0 && args[0] == "network-apply" {
		flags := flag.NewFlagSet("network-apply", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "private reviewed network plan")
		approval := flags.String("approve", "", "exact reviewed observation digest")
		stateDir := flags.String("state-dir", "/var/lib/oikela/managed-network", "private durable operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *approval == "" || *stateDir == "" {
			return fmt.Errorf("network apply requires a private plan, exact approval and nonempty state directory")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("network apply requires scoped administrator access before recording intent")
		}
		if err := managedhome.RequireLocalManagedDHCPHelper(); err != nil {
			return err
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.ManagedNetworkPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("network plan could not be read: %w", err)
		}
		store := &managedhome.FileDurableOperationStore{Dir: *stateDir}
		return managedhome.ApplyManagedNetworkPlan(ctx, plan, *approval, managedhome.LocalManagedNetworkAgent{}, store)
	}
	if len(args) > 0 && args[0] == "network-isolation-review" {
		flags := flag.NewFlagSet("network-isolation-review", flag.ContinueOnError)
		planFile := flags.String("network-plan", "", "original private reviewed network plan")
		creationDir := flags.String("network-state-dir", "/var/lib/oikela/managed-network", "original network operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *creationDir == "" {
			return fmt.Errorf("network isolation review needs the original plan and operation record")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var original managedhome.ManagedNetworkPlan
		if err := json.Unmarshal(data, &original); err != nil {
			return fmt.Errorf("original network plan could not be read: %w", err)
		}
		plan, err := managedhome.ReviewManagedNetworkIsolation(ctx, original, managedhome.LocalManagedNetworkAgent{},
			&managedhome.FileDurableOperationStore{Dir: *creationDir})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(plan)
	}
	if len(args) > 0 && args[0] == "network-isolation-status" {
		flags := flag.NewFlagSet("network-isolation-status", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "original private reviewed isolation plan")
		creationDir := flags.String("network-state-dir", "/var/lib/oikela/managed-network", "existing bridge creation operation directory")
		isolationDir := flags.String("isolation-state-dir", "/var/lib/oikela/network-isolation", "existing routing isolation operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *creationDir == "" || *isolationDir == "" {
			return fmt.Errorf("network isolation status needs the original plan and both nonempty operation directories")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("network isolation status requires scoped administrator access")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.ManagedNetworkIsolationPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("network isolation plan could not be read: %w", err)
		}
		status, err := managedhome.ObserveCompletedManagedNetworkIsolation(ctx, plan, managedhome.LocalManagedNetworkAgent{},
			&managedhome.FileDurableOperationStore{Dir: *creationDir},
			&managedhome.FileDurableOperationStore{Dir: *isolationDir})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	}
	if len(args) > 0 && args[0] == "network-rollback-review" {
		flags := flag.NewFlagSet("network-rollback-review", flag.ContinueOnError)
		planFile := flags.String("network-plan", "", "original private reviewed network plan")
		creationDir := flags.String("network-state-dir", "/var/lib/oikela/managed-network", "original network operation directory")
		isolationDir := flags.String("isolation-state-dir", "/var/lib/oikela/network-isolation", "isolation operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *creationDir == "" || *isolationDir == "" {
			return fmt.Errorf("network rollback review needs the original plan and two operation records")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var original managedhome.ManagedNetworkPlan
		if err := json.Unmarshal(data, &original); err != nil {
			return fmt.Errorf("original network plan could not be read: %w", err)
		}
		plan, err := managedhome.ReviewManagedNetworkRollback(ctx, original, managedhome.LocalManagedNetworkAgent{},
			&managedhome.FileDurableOperationStore{Dir: *creationDir},
			&managedhome.FileDurableOperationStore{Dir: *isolationDir})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(plan)
	}
	if len(args) > 0 && args[0] == "network-rollback-apply" {
		flags := flag.NewFlagSet("network-rollback-apply", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "private reviewed network rollback plan")
		approval := flags.String("approve", "", "exact reviewed rollback digest")
		creationDir := flags.String("network-state-dir", "/var/lib/oikela/managed-network", "original network operation directory")
		isolationDir := flags.String("isolation-state-dir", "/var/lib/oikela/network-isolation", "isolation operation directory")
		rollbackDir := flags.String("state-dir", "/var/lib/oikela/network-rollback", "private rollback operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *approval == "" || *creationDir == "" || *isolationDir == "" || *rollbackDir == "" {
			return fmt.Errorf("network rollback needs a private plan, exact approval and separate operation directory")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("network rollback requires scoped administrator access before recording intent")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.ManagedNetworkRollbackPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("rollback plan could not be read: %w", err)
		}
		return managedhome.ApplyManagedNetworkRollback(ctx, plan, *approval, managedhome.LocalManagedNetworkAgent{},
			&managedhome.FileDurableOperationStore{Dir: *creationDir},
			&managedhome.FileDurableOperationStore{Dir: *isolationDir},
			&managedhome.FileDurableOperationStore{Dir: *rollbackDir})
	}
	if len(args) > 0 && args[0] == "network-isolation-apply" {
		flags := flag.NewFlagSet("network-isolation-apply", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "private reviewed network isolation plan")
		approval := flags.String("approve", "", "exact reviewed isolation digest")
		creationDir := flags.String("network-state-dir", "/var/lib/oikela/managed-network", "original network operation directory")
		isolationDir := flags.String("state-dir", "/var/lib/oikela/network-isolation", "private isolation operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *approval == "" || *creationDir == "" || *isolationDir == "" || *creationDir == *isolationDir {
			return fmt.Errorf("network isolation needs a plan, exact approval and separate operation directories")
		}
		if os.Geteuid() != 0 {
			return fmt.Errorf("network isolation requires scoped administrator access before recording intent")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.ManagedNetworkIsolationPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("isolation plan could not be read: %w", err)
		}
		return managedhome.ApplyManagedNetworkIsolation(ctx, plan, *approval, managedhome.LocalManagedNetworkAgent{},
			&managedhome.FileDurableOperationStore{Dir: *creationDir}, &managedhome.FileDurableOperationStore{Dir: *isolationDir})
	}
	if len(args) > 0 && args[0] == "compute-pool-review" {
		flags := flag.NewFlagSet("compute-pool-review", flag.ContinueOnError)
		observationFile := flags.String("observation", "", "private compute observation")
		disk := flags.String("disk", "", "selected blank workload disk identity")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *observationFile == "" || *disk == "" {
			return fmt.Errorf("compute pool review needs an observation and selected disk")
		}
		data, err := os.ReadFile(*observationFile)
		if err != nil {
			return err
		}
		var observation managedhome.ComputePoolObservation
		if err := json.Unmarshal(data, &observation); err != nil {
			return fmt.Errorf("compute pool observation could not be read: %w", err)
		}
		plan, err := managedhome.ReviewComputePool(observation, *disk)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(plan)
	}
	if len(args) > 0 && args[0] == "compute-pool-apply" {
		flags := flag.NewFlagSet("compute-pool-apply", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "private reviewed compute pool plan")
		approval := flags.String("approve", "", "exact reviewed observation digest")
		stateDir := flags.String("state-dir", "/var/lib/oikela/compute-pool", "private durable operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *approval == "" || *stateDir == "" {
			return fmt.Errorf("compute pool apply requires a plan, approval and nonempty state directory")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.ComputePoolPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("compute pool plan could not be read: %w", err)
		}
		store := &managedhome.FileDurableOperationStore{Dir: *stateDir}
		return managedhome.ApplyComputePoolPlan(ctx, plan, *approval, managedhome.LocalComputePoolAgent{}, store)
	}
	if len(args) > 0 && args[0] == "mirror-review" {
		flags := flag.NewFlagSet("mirror-review", flag.ContinueOnError)
		observationFile := flags.String("observation", "", "private storage observation")
		first := flags.String("disk-one", "", "first selected mirror disk identity")
		second := flags.String("disk-two", "", "second selected mirror disk identity")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *observationFile == "" || *first == "" || *second == "" {
			return fmt.Errorf("mirror review needs a storage observation and two selected disk identities")
		}
		data, err := os.ReadFile(*observationFile)
		if err != nil {
			return err
		}
		var observation managedhome.StorageMirrorObservation
		if err := json.Unmarshal(data, &observation); err != nil {
			return fmt.Errorf("storage observation could not be read: %w", err)
		}
		plan, err := managedhome.ReviewStorageMirror(observation, [2]string{*first, *second})
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(plan)
	}
	if len(args) > 0 && args[0] == "mirror-apply" {
		flags := flag.NewFlagSet("mirror-apply", flag.ContinueOnError)
		planFile := flags.String("plan-file", "", "private reviewed mirror plan")
		approval := flags.String("approve", "", "exact reviewed observation digest")
		approvedFile := flags.String("approved-observation", "", "original private observation for a journal-bound retry")
		stateDir := flags.String("state-dir", "/var/lib/oikela/storage-mirror", "private durable operation directory")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *planFile == "" || *approval == "" {
			return fmt.Errorf("mirror apply requires a private plan file and exact approval digest")
		}
		approvedFlagGiven := false
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "approved-observation" {
				approvedFlagGiven = true
			}
		})
		if approvedFlagGiven && *approvedFile == "" {
			return fmt.Errorf("an explicitly requested original observation cannot be empty")
		}
		data, err := os.ReadFile(*planFile)
		if err != nil {
			return err
		}
		var plan managedhome.StorageMirrorPlan
		if err := json.Unmarshal(data, &plan); err != nil {
			return fmt.Errorf("storage mirror plan could not be read: %w", err)
		}
		var approved *managedhome.StorageMirrorObservation
		if *approvedFile != "" {
			original, err := os.ReadFile(*approvedFile)
			if err != nil {
				return err
			}
			approved = new(managedhome.StorageMirrorObservation)
			if err := json.Unmarshal(original, approved); err != nil {
				return fmt.Errorf("original private observation could not be read: %w", err)
			}
		}
		store := &managedhome.FileDurableOperationStore{Dir: *stateDir}
		return managedhome.ApplyStorageMirrorPlanWithEvidence(ctx, plan, *approval, approved, managedhome.LocalStorageMirrorAgent{}, store)
	}
	if len(args) > 0 && args[0] == "review" {
		flags := flag.NewFlagSet("review", flag.ContinueOnError)
		computeFile := flags.String("compute", "", "private compute observation")
		storageFile := flags.String("storage", "", "private storage observation")
		computeDisk := flags.String("compute-disk", "", "selected workload disk identity")
		storageDiskOne := flags.String("storage-disk-one", "", "first selected mirror disk identity")
		storageDiskTwo := flags.String("storage-disk-two", "", "second selected mirror disk identity")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || *computeFile == "" || *storageFile == "" || *computeDisk == "" || *storageDiskOne == "" || *storageDiskTwo == "" {
			return fmt.Errorf("review needs both observations and three selected disk identities")
		}
		var compute, storage managedhome.FreshHost
		for _, input := range []struct {
			path string
			host *managedhome.FreshHost
		}{{*computeFile, &compute}, {*storageFile, &storage}} {
			data, err := os.ReadFile(input.path)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(data, input.host); err != nil {
				return fmt.Errorf("host observation could not be read: %w", err)
			}
		}
		plan, err := managedhome.ReviewFreshPair(compute, storage, managedhome.FreshPairSelection{
			ComputeDisk: *computeDisk, StorageDisks: [2]string{*storageDiskOne, *storageDiskTwo},
		})
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(plan)
	}
	return fmt.Errorf("usage: oikela-host observe | storage-observe | review ... | mirror-review ... | mirror-apply --plan-file FILE --approve DIGEST")
}

func readStrictPlan(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("plan has extra data")
	}
	return nil
}
