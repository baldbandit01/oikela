//go:build linux

package backup

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

type mountedEntry struct {
	MountedDestination
	id       string
	readOnly bool
}

func mountField(value string) string {
	return strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\").Replace(value)
}

func readMountedEntries(reader io.Reader) ([]mountedEntry, error) {
	var entries []mountedEntry
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		left, right, ok := strings.Cut(scanner.Text(), " - ")
		fields, fs := strings.Fields(left), strings.Fields(right)
		if !ok || len(fields) < 6 || len(fs) < 3 {
			return nil, fmt.Errorf("unexpected mounted storage inventory")
		}
		entry := mountedEntry{MountedDestination: MountedDestination{Path: mountField(fields[4]), Source: mountField(fs[1]), Filesystem: fs[0], Device: fields[2], Root: mountField(fields[3])}, id: fields[0]}
		entry.readOnly = strings.Contains(","+fields[5]+",", ",ro,") || strings.Contains(","+fs[2]+",", ",ro,")
		entries = append(entries, entry)
	}
	return entries, scanner.Err()
}

func mountedInventory() ([]mountedEntry, error) {
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return readMountedEntries(file)
}

func isBackupMount(entry mountedEntry, rootDevice string) bool {
	if entry.readOnly || entry.Device == rootDevice || entry.Root != "/" || !filepath.IsAbs(entry.Path) ||
		strings.ContainsAny(entry.Path, "\n\r\t\x00") || strings.ContainsAny(entry.Source, "\n\r\t\x00") {
		return false
	}
	path := filepath.Clean(entry.Path)
	if !strings.HasPrefix(path, "/mnt/") && !strings.HasPrefix(path, "/media/") && !strings.HasPrefix(path, "/run/media/") && !strings.HasPrefix(path, "/srv/") {
		return false
	}
	switch entry.Filesystem {
	case "ext4", "xfs", "btrfs", "exfat", "vfat", "ntfs3", "nfs", "nfs4", "cifs":
		return true
	}
	return false
}

func availableMountedEntries(entries []mountedEntry) []mountedEntry {
	rootDevice := ""
	for _, entry := range entries {
		if entry.Path == "/" {
			rootDevice = entry.Device
		}
	}
	if rootDevice == "" {
		return nil
	}
	var result []mountedEntry
	for _, entry := range entries {
		if isBackupMount(entry, rootDevice) {
			result = append(result, entry)
		}
	}
	return result
}

func DiscoverMountedDestinations() ([]MountedDestination, error) {
	entries, err := mountedInventory()
	if err != nil {
		return nil, err
	}
	var result []MountedDestination
	for _, entry := range availableMountedEntries(entries) {
		// The user must be able to create the operation-owned repository.
		if unix.Access(entry.Path, unix.W_OK|unix.X_OK) == nil {
			result = append(result, entry.MountedDestination)
		}
	}
	return result, nil
}

func openReviewedMount(destination MountedDestination) (*os.File, error) {
	entries, err := mountedInventory()
	if err != nil {
		return nil, err
	}
	var reviewed mountedEntry
	for _, entry := range availableMountedEntries(entries) {
		if entry.MountedDestination == destination {
			reviewed = entry
			break
		}
	}
	if reviewed.id == "" {
		return nil, fmt.Errorf("the reviewed backup filesystem is no longer mounted")
	}
	fd, err := unix.Open(destination.Path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("could not open the reviewed mounted filesystem")
	}
	file := os.NewFile(uintptr(fd), destination.Path)
	info, err := os.ReadFile(fmt.Sprintf("/proc/self/fdinfo/%d", fd))
	if err != nil || !strings.Contains(string(info), "mnt_id:\t"+reviewed.id+"\n") {
		file.Close()
		return nil, fmt.Errorf("the opened filesystem does not match the reviewed mount")
	}
	return file, nil
}

// CheckMountedSpace checks the selected destination before saving credentials.
// The directory creation path repeats this on its own reviewed descriptor.
func CheckMountedSpace(destination MountedDestination) error {
	mount, err := openReviewedMount(destination)
	if err != nil {
		return err
	}
	defer mount.Close()
	stats, err := mountStats(int(mount.Fd()))
	if err != nil {
		return err
	}
	return checkSetupCapacity(stats)
}

func mountStats(fd int) (unix.Statfs_t, error) {
	var stats unix.Statfs_t
	if err := unix.Fstatfs(fd, &stats); err != nil {
		return stats, fmt.Errorf("Oikela couldn’t check space on this drive. Reconnect it and try again.")
	}
	return stats, nil
}

// A known shortage can block creation. Positive free space cannot establish
// that the first household backup fits, or that the physical pool is separate.
func checkSetupCapacity(stats unix.Statfs_t) error {
	if err := checkWriteCapacity(stats); err != nil {
		return err
	}
	// A new folder needs a second entry for the ownership marker.
	if stats.Files > 0 && stats.Ffree == 1 {
		return fmt.Errorf("This backup drive doesn’t have room for setup. Free up space and try again.")
	}
	return nil
}

func checkCaptureSpace(repo *os.File) error {
	stats, err := mountStats(int(repo.Fd()))
	if err != nil {
		return err
	}
	return checkWriteCapacity(stats)
}

func checkWriteCapacity(stats unix.Statfs_t) error {
	if stats.Blocks == 0 || stats.Bsize <= 0 || stats.Bfree > stats.Blocks || stats.Bavail > stats.Bfree {
		return fmt.Errorf("Oikela couldn’t confirm available space. Check this drive and try again.")
	}
	// Use blocks available to the caller. Some filesystems omit inode counts.
	if stats.Bavail == 0 || (stats.Files > 0 && stats.Ffree == 0) {
		return ErrDestinationFull
	}
	return nil
}

func createBackupDirectory(fd int, name string, stats unix.Statfs_t) (bool, error) {
	if err := checkSetupCapacity(stats); err != nil {
		return false, err
	}
	switch err := unix.Mkdirat(fd, name, 0700); err {
	case nil:
		return true, nil
	case unix.EEXIST:
		return false, nil // Caller still checks the existing marker.
	case unix.ENOSPC, unix.EDQUOT:
		return false, fmt.Errorf("This backup drive ran out of space. Free up space and try again.")
	default:
		return false, err
	}
}

func openMountRepository(binding Binding, create bool) (*os.File, error) {
	if binding.Mount == nil || !operationID.MatchString(binding.RepositoryID) {
		return nil, fmt.Errorf("invalid mounted backup repository")
	}
	mount, err := openReviewedMount(*binding.Mount)
	if err != nil {
		return nil, err
	}
	defer mount.Close()
	fd := int(mount.Fd())
	name := "oikela-backup-" + binding.RepositoryID
	created := false
	if create {
		stats, err := mountStats(fd)
		if err != nil {
			return nil, err
		}
		created, err = createBackupDirectory(fd, name, stats)
		if err != nil {
			return nil, err
		}
	}
	repoFD, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("the reviewed backup repository directory is unavailable")
	}
	repo := os.NewFile(uintptr(repoFD), name)
	defer func() {
		if err != nil {
			repo.Close()
		}
	}()
	if created {
		var markerFD int
		markerFD, err = unix.Openat(repoFD, "oikela-repository", unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
		if err != nil {
			return nil, err
		}
		marker := os.NewFile(uintptr(markerFD), "oikela-repository")
		_, writeErr := marker.WriteString(binding.RepositoryID + "\n")
		syncErr := marker.Sync()
		closeErr := marker.Close()
		if writeErr != nil || syncErr != nil || closeErr != nil {
			err = fmt.Errorf("could not persist the backup repository ownership marker")
			return nil, err
		}
		if err = repo.Sync(); err != nil {
			return nil, err
		}
		if err = mount.Sync(); err != nil {
			return nil, err
		}
	}
	var markerFD int
	markerFD, err = unix.Openat(repoFD, "oikela-repository", unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("the mounted backup directory has no matching ownership marker")
	}
	marker := os.NewFile(uintptr(markerFD), "oikela-repository")
	data, readErr := io.ReadAll(io.LimitReader(marker, 128))
	marker.Close()
	if readErr != nil || string(data) != binding.RepositoryID+"\n" {
		err = fmt.Errorf("the backup repository ownership marker changed")
		return nil, err
	}
	return repo, nil
}
