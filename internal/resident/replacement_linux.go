package resident

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"
	"oikela/internal/backup"
)

var archiveDigest = regexp.MustCompile("^[a-f0-9]{64}$")
var captureID = regexp.MustCompile("^[a-f0-9]{24}$")

// RecoverHouseholdArchive retrieves a recovery point onto a clean machine.
// The output is private recovery material for review and rebinding, never live state.
func RecoverHouseholdArchive(ctx context.Context, binding backup.Binding, receipt backup.Receipt, destination, toolCache string, maxBytes int64) error {
	return RecoverHouseholdArchiveWithScratch(ctx, binding, receipt, destination, toolCache, "", maxBytes)
}

// RecoverHouseholdArchiveWithScratch allows a private temporary archive on
// another filesystem. The extraction and atomic rename stay on the target.
func RecoverHouseholdArchiveWithScratch(ctx context.Context, binding backup.Binding, receipt backup.Receipt, destination, toolCache, archiveScratch string, maxBytes int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !filepath.IsAbs(destination) || !archiveDigest.MatchString(receipt.SHA256) || maxBytes <= 0 {
		return fmt.Errorf("recovery requires an absolute destination, verified SHA-256 and positive size limit")
	}
	destination = filepath.Clean(destination)
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		return fmt.Errorf("choose a new recovery destination")
	}
	scratch, err := os.MkdirTemp(filepath.Dir(destination), ".oikela-recovery-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	if archiveScratch == "" {
		archiveScratch = scratch
	}
	file, err := privateRecoveryArchive(archiveScratch)
	if err != nil {
		return err
	}
	defer file.Close()
	if toolCache == "" {
		toolCache = filepath.Join(scratch, "tools")
	} else if !filepath.IsAbs(toolCache) {
		return fmt.Errorf("the recovery tool cache path must be absolute")
	}
	binary, err := backup.EnsureBinary(ctx, toolCache)
	if err != nil {
		return err
	}
	client, err := backup.NewClient(binary, filepath.Join(scratch, "repository"), binding)
	if err != nil {
		return err
	}
	defer client.Close()
	hash := sha256.New()
	if err := client.Retrieve(ctx, receipt.SnapshotID, &limitedArchiveWriter{Writer: io.MultiWriter(file, hash), remaining: maxBytes}); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != receipt.SHA256 {
		return fmt.Errorf("recovered archive did not match the independently held receipt")
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("could not finish writing the temporary archive: %w", err)
	}
	// Measure after download so shared storage already reflects the archive.
	var space unix.Statfs_t
	if err := unix.Statfs(scratch, &space); err != nil {
		return fmt.Errorf("could not check recovery destination space: %w", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := checkRecoverySpace(recoveryReader{file, ctx}, space); err != nil {
		return err
	}
	return publishRecovery(ctx, file, scratch, destination, receipt.SHA256)
}

// Preserve seek-based tar skipping while checking for cancellation between reads.
type recoveryReader struct {
	io.ReadSeeker
	ctx context.Context
}

func (r recoveryReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.ReadSeeker.Read(p)
}

// The caller owns the private scratch directory and removes it on return.
// Existing internal callers exercise archive/profile validation without a
// separate receipt. Production recovery passes the independently held digest.
func publishRecovery(ctx context.Context, source io.ReadSeeker, scratch, destination string, digest ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file := recoveryReader{source, ctx}
	output := filepath.Join(scratch, "recovered")
	if err := os.Mkdir(output, 0700); err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	// Recheck the actual bytes consumed from temporary storage, including
	// any trailing record padding beyond the tar end marker.
	readback := sha256.New()
	stream := io.TeeReader(file, readback)
	if err := extractRecovery(stream, output); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return err
	}
	if len(digest) > 0 && hex.EncodeToString(readback.Sum(nil)) != digest[0] {
		return fmt.Errorf("temporary archive changed during recovery. Check the temporary drive and retry")
	}
	marker, err := readRecoveryRecord(filepath.Join(output, "capture-complete"))
	if err != nil || !captureID.MatchString(strings.TrimSuffix(string(marker), "\n")) {
		return fmt.Errorf("invalid household capture marker")
	}
	verifier, err := readRecoveryRecord(filepath.Join(output, "controller", "recovery.sha256"))
	if err != nil {
		return err
	}
	if _, _, ok := recoveryHashParts(string(verifier)); !ok {
		return fmt.Errorf("invalid independent recovery verifier")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = os.Stat(filepath.Join(output, "guest", "oikela-home-portal"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	portal := err == nil
	profile := legacyPhotosArchive
	profileRecord, profileErr := readRecoveryRecord(filepath.Join(output, "guest", "archive-profile"))
	if profileErr == nil {
		switch string(profileRecord) {
		case string(coreOnlyArchive) + "\n":
			profile = coreOnlyArchive
		case string(coreWithPhotosArchive) + "\n":
			profile = coreWithPhotosArchive
		default:
			return errInvalidHouseholdArchive
		}
	} else if !os.IsNotExist(profileErr) {
		return profileErr
	}
	err = verifyHouseholdArchiveProfile(file, strings.TrimSuffix(string(marker), "\n"), string(verifier), portal, profile)
	// Verification normalizes read failures to an invalid archive. A cancelled
	// operation says nothing about the health of the backup.
	if cancelled := ctx.Err(); cancelled != nil {
		return cancelled
	}
	if err != nil {
		return err
	}
	return unix.Renameat2(unix.AT_FDCWD, output, unix.AT_FDCWD, destination, unix.RENAME_NOREPLACE)
}

func readRecoveryRecord(name string) ([]byte, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, 1024))
}

type limitedArchiveWriter struct {
	io.Writer
	remaining int64
}

func (w *limitedArchiveWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, fmt.Errorf("backup exceeds the reviewed recovery size limit")
	}
	n, err := w.Writer.Write(p)
	w.remaining -= int64(n)
	return n, err
}

func extractRecovery(source io.Reader, destination string) error {
	reader := tar.NewReader(source)
	tree := recoveryTree{}
	for {
		entry, err := reader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name, err := tree.add(entry)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, name)
		switch entry.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return err
			}
			file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(file, reader)
			syncErr, closeErr := file.Sync(), file.Close()
			if copyErr != nil {
				return copyErr
			}
			if syncErr != nil {
				return syncErr
			}
			if closeErr != nil {
				return closeErr
			}
		default:
			return fmt.Errorf("recovery archive contains an unsupported entry type")
		}
	}
}
