package resident

import (
	"archive/tar"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

// Unlink before writing any private bytes. A process exit releases the file
// even when the caller cannot run its deferred cleanup.
func privateRecoveryArchive(dir string) (*os.File, error) {
	dir = filepath.Clean(dir)
	info, err := os.Lstat(dir)
	if !filepath.IsAbs(dir) || err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, fmt.Errorf("choose an existing absolute, private archive scratch directory owned by the recovery user")
	}
	file, err := os.CreateTemp(dir, ".oikela-archive-")
	if err != nil {
		return nil, fmt.Errorf("cannot create the temporary recovery archive: %w", err)
	}
	if err := os.Remove(file.Name()); err != nil {
		file.Close()
		return nil, fmt.Errorf("temporary storage must support removing an open private file: %w", err)
	}
	return file, nil
}

// Only inspect an archive after its receipt digest matches. This estimates
// extracted data blocks and distinct filesystem entries, not metadata,
// quotas, concurrent writes or the space needed to start the applications.
func checkRecoverySpace(source io.Reader, space unix.Statfs_t) error {
	unit := space.Frsize
	if unit <= 0 {
		unit = space.Bsize
	}
	if unit <= 0 {
		return fmt.Errorf("cannot determine recovery destination block size")
	}
	available := space.Bavail
	tree := recoveryTree{}
	reader := tar.NewReader(source)
	for {
		h, err := reader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tree.add(h); err != nil {
			return err
		}
		// Account for the output directory too. Some filesystems do not
		// report a fixed inode pool.
		if space.Files != 0 && uint64(len(tree)) >= space.Ffree {
			return fmt.Errorf("the recovery drive has too few free file entries for this backup. Choose a different destination")
		}
		if h.Typeflag != tar.TypeReg || h.Size == 0 {
			continue
		}
		blocks := uint64(1 + (h.Size-1)/unit)
		if blocks > available {
			return fmt.Errorf("the recovery drive has too little free space for the extracted files. Choose a larger destination or place the temporary archive on a separate drive with --archive-scratch")
		}
		available -= blocks
	}
}
