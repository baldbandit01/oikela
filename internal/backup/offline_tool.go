package backup

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// KopiaLicense accompanies a household's copy of its own cached executable.
//
//go:embed kopia-LICENSE.txt
var KopiaLicense string

// CachedTool snapshots the exact bytes to be saved. Never fetch a missing
// executable or reopen a path after verifying it.
func CachedTool(directory string) ([]byte, error) {
	const size = 52482232 // pinned Linux AMD64 binary, Kopia 0.23.1
	invalid := errors.New("verified backup tool unavailable")
	path := filepath.Join(directory, "kopia-"+Version)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0700 || info.Size() != size {
		return nil, invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, invalid
	}
	data := make([]byte, size)
	if _, err = io.ReadFull(f, data); err != nil {
		return nil, invalid
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != binaryDigest {
		return nil, invalid
	}
	return data, nil
}
