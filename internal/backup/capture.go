package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrDestinationFull means no new archive was started on the mounted drive.
var ErrDestinationFull = errors.New("The backup drive is full. Free up space on that drive and try again.")

type Receipt struct{ SnapshotID, SHA256 string }

// Capture streams an archive to the verified repository, then reads every byte
// from the committed object. An interrupted write is reconciled by its unique
// source and description before any new snapshot is attempted.
func (c Client) Capture(ctx context.Context, id, series string, produce func(io.Writer) error, verify func(io.Reader) error) (Receipt, error) {
	return c.capture(ctx, id, series, produce, verify, checkCaptureSpace)
}

func (c Client) capture(ctx context.Context, id, series string, produce func(io.Writer) error, verify func(io.Reader) error, checkSpace func(*os.File) error) (Receipt, error) {
	if !operationID.MatchString(id) || (series != "" && !operationID.MatchString(series)) {
		return Receipt{}, fmt.Errorf("invalid household backup operation")
	}
	if err := c.Connect(ctx); err != nil {
		return Receipt{}, err
	}
	source := filepath.Join(c.directory, "household-"+id)
	if series != "" {
		source = filepath.Join(c.directory, "household-series-"+series)
	}
	description := "Oikela household backup " + id
	find := func() (*snapshot, error) {
		if series == "" {
			return c.findProof(ctx, source, description)
		}
		return c.findCapture(ctx, source, id, description)
	}
	result, err := find()
	if err != nil {
		return Receipt{}, err
	}
	expected := ""
	if result == nil {
		// A previous attempt may already have committed. Keep reconciliation
		// available on a full drive and stop before pausing any household apps.
		if c.repository != nil {
			if err := checkSpace(c.repository); err != nil {
				return Receipt{}, err
			}
		}
		cmd := c.command(ctx, "snapshot", "create", source, "--stdin-file=household.tar", "--description="+description, "--tags=operation:"+id, "--json", "--no-send-snapshot-report", "--fail-fast", "--force-disable-actions")
		input, err := cmd.StdinPipe()
		if err != nil {
			return Receipt{}, err
		}
		if err := cmd.Start(); err != nil {
			return Receipt{}, fmt.Errorf("the household backup could not start")
		}
		hash := sha256.New()
		captureErr := produce(io.MultiWriter(input, hash))
		if captureErr != nil {
			_ = cmd.Process.Kill()
		}
		closeErr := input.Close()
		waitErr := cmd.Wait()
		if captureErr != nil {
			return Receipt{}, captureErr
		}
		if closeErr != nil || waitErr != nil {
			return Receipt{}, fmt.Errorf("the household backup write could not be confirmed; retry to check the recorded snapshot")
		}
		expected = hex.EncodeToString(hash.Sum(nil))
		result, err = find()
		if err != nil || result == nil {
			return Receipt{}, fmt.Errorf("the household snapshot could not be read back")
		}
	}
	restore := c.command(ctx, "show", result.RootEntry.Object+"/household.tar")
	output, err := restore.StdoutPipe()
	if err != nil {
		return Receipt{}, err
	}
	if err := restore.Start(); err != nil {
		return Receipt{}, fmt.Errorf("the verified repository could not begin restoring the household archive")
	}
	hash := sha256.New()
	restored := io.TeeReader(output, hash)
	verifyErr := verify(restored)
	_, readErr := io.Copy(io.Discard, restored)
	waitErr := restore.Wait()
	if readErr != nil || waitErr != nil {
		return Receipt{}, fmt.Errorf("the household archive could not be restored in full")
	}
	if verifyErr != nil {
		return Receipt{}, verifyErr
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if expected != "" && digest != expected {
		return Receipt{}, fmt.Errorf("restored household backup contents differ from the original capture")
	}
	return Receipt{SnapshotID: result.ID, SHA256: digest}, nil
}

func (c Client) findCapture(ctx context.Context, source, id, description string) (*snapshot, error) {
	output, err := c.run(ctx, "snapshot", "list", source, "--show-identical", "--tags=operation:"+id, "--json")
	if err != nil {
		return nil, err
	}
	var list []snapshot
	if err := json.Unmarshal(output, &list); err != nil {
		return nil, fmt.Errorf("the backup provider returned an unreadable household snapshot list")
	}
	if len(list) == 0 {
		return nil, nil
	}
	if len(list) != 1 || list[0].Description != description || list[0].Source.Path != source || list[0].ID == "" || list[0].RootEntry.Object == "" {
		return nil, fmt.Errorf("the household backup operation did not match a unique snapshot")
	}
	return &list[0], nil
}
