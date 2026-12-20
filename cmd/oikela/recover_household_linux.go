package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"oikela/internal/backup"
	"oikela/internal/resident"
)

func init() { householdRecovery = runHouseholdRecovery }
func runHouseholdRecovery(ctx context.Context, args []string) error {
	return recoverWithInput(ctx, args, os.Stdin)
}

func recoverWithInput(ctx context.Context, args []string, inputFile io.Reader) error {
	flags := flag.NewFlagSet("recover-household", flag.ContinueOnError)
	dest := flags.String("output", "", "new private recovery material directory")
	id := flags.String("snapshot", "", "snapshot ID from the independent receipt")
	digest := flags.String("sha256", "", "archive SHA-256 from the independent receipt")
	cache := flags.String("tool-cache", "", "optional private cache for the verified Kopia executable")
	mounted := flags.String("mounted-destination", "", "current mount path of the independently held backup drive")
	scratch := flags.String("archive-scratch", "", "existing private directory for the temporary archive, optionally on another drive")
	limit := flags.Int64("max-bytes", 0, "reviewed maximum archive size")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected recovery argument")
	}
	var raw backup.Binding
	input := json.NewDecoder(io.LimitReader(inputFile, 8192))
	input.DisallowUnknownFields()
	if err := input.Decode(&raw); err != nil || raw == (backup.Binding{}) {
		return fmt.Errorf("the recovery receipt alone cannot open a backup. Provide the saved private backup connection and credentials as JSON on standard input. For a connected drive, use its repository ID and backup password with --mounted-destination")
	}
	var extra any
	if input.Decode(&extra) != io.EOF {
		return fmt.Errorf("unexpected backup binding data")
	}
	var binding backup.Binding
	var err error
	if *mounted != "" {
		destinations, discoverErr := backup.DiscoverMountedDestinations()
		if discoverErr != nil {
			return discoverErr
		}
		for _, destination := range destinations {
			if destination.Path == *mounted {
				binding, err = backup.NewMountedBinding(destination, raw.RepositoryID, raw.Password)
				break
			}
		}
		if err == nil && binding.Mount == nil {
			return fmt.Errorf("the supplied destination is not an available mounted backup filesystem")
		}
	} else if raw.Mount != nil {
		binding, err = backup.NewMountedBinding(*raw.Mount, raw.RepositoryID, raw.Password)
	} else {
		binding, err = backup.NewBinding(raw.URL, raw.Fingerprint, raw.Username, raw.Hostname, raw.Password)
	}
	if err != nil {
		return err
	}
	return resident.RecoverHouseholdArchiveWithScratch(ctx, binding, backup.Receipt{SnapshotID: *id, SHA256: *digest}, *dest, *cache, *scratch, *limit)
}
