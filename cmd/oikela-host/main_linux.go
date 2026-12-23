//go:build linux

// Command oikela-host is the native host preparation helper. Its current
// observe and review actions are read-only; they do not install or erase.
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
	return fmt.Errorf("usage: oikela-host observe | review --compute FILE --storage FILE --compute-disk ID --storage-disk-one ID --storage-disk-two ID")
}
