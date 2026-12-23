//go:build linux

package managedhome

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// ObserveLocalFreshHost performs only read-only inspection on the machine
// where it runs. The resulting preview still needs explicit disk selection,
// authorization and a fresh readback before any preparation action.
func ObserveLocalFreshHost(ctx context.Context) (FreshHost, error) {
	var host FreshHost
	var err error
	if host.Name, err = os.Hostname(); err != nil || host.Name == "" {
		return FreshHost{}, fmt.Errorf("host name could not be verified")
	}
	machineID, err := os.ReadFile("/etc/machine-id")
	if err != nil || strings.TrimSpace(string(machineID)) == "" {
		return FreshHost{}, fmt.Errorf("machine identity could not be verified")
	}
	host.MachineID = strings.TrimSpace(string(machineID))
	osRelease, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return FreshHost{}, fmt.Errorf("operating system could not be verified: %w", err)
	}
	host.OSID, host.VersionID = freshOSRelease(osRelease)
	host.Architecture = runtime.GOARCH
	if host.Architecture == "amd64" {
		host.Architecture = "x86_64"
	}
	host.CPUThreads = uint64(runtime.NumCPU())
	memory, err := os.Open("/proc/meminfo")
	if err != nil {
		return FreshHost{}, fmt.Errorf("memory could not be verified: %w", err)
	}
	scanner := bufio.NewScanner(memory)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) == 3 && fields[0] == "MemTotal:" && fields[2] == "kB" {
			kilobytes, parseErr := strconv.ParseUint(fields[1], 10, 64)
			if parseErr == nil && kilobytes <= ^uint64(0)/1024 {
				host.MemoryBytes = kilobytes * 1024
			}
			break
		}
	}
	closeErr := memory.Close()
	if scanner.Err() != nil || closeErr != nil || host.MemoryBytes == 0 {
		return FreshHost{}, fmt.Errorf("memory could not be verified")
	}
	output, err := exec.CommandContext(ctx, "lsblk", "-e7", "-J", "-b", "-o", "NAME,PATH,TYPE,SIZE,FSTYPE,MOUNTPOINTS,RO,RM").Output()
	if err != nil {
		return FreshHost{}, fmt.Errorf("disk inventory could not be read: %w", err)
	}
	if host.Disks, err = ParseFreshBlockDevices(output); err != nil {
		return FreshHost{}, err
	}
	links, err := os.ReadDir("/dev/disk/by-id")
	if err != nil {
		return FreshHost{}, fmt.Errorf("stable disk identities could not be read: %w", err)
	}
	for _, link := range links {
		name := link.Name()
		if link.Type()&os.ModeSymlink == 0 || !freshHardwareLink(name) {
			continue
		}
		path := filepath.Join("/dev/disk/by-id", name)
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			continue
		}
		for index := range host.Disks {
			if resolved == host.Disks[index].Path && host.Disks[index].StableID == "" {
				host.Disks[index].StableID = path
			}
		}
	}
	for index := range host.Disks {
		disk := &host.Disks[index]
		if len(disk.Children) != 0 {
			continue
		}
		args := []string{"wipefs", "-n", disk.Path}
		command := "sudo"
		if os.Geteuid() == 0 {
			command, args = "wipefs", args[1:]
		} else {
			args = append([]string{"-n"}, args...)
		}
		signatures, err := exec.CommandContext(ctx, command, args...).Output()
		if err != nil {
			return FreshHost{}, fmt.Errorf("disk signatures could not be verified: %w", err)
		}
		disk.SignaturesChecked = true
		disk.HasSignatures = len(strings.TrimSpace(string(signatures))) != 0
	}
	_, host.IncusPresent = freshLookPath("incus")
	_, host.ZFSPresent = freshLookPath("zpool")
	incusPackages, err := freshPackagesPresent(ctx, "incus", "incus-base", "incus-client")
	if err != nil {
		return FreshHost{}, err
	}
	zfsPackages, err := freshPackagesPresent(ctx, "zfsutils-linux", "zfs-dkms", "zfs-zed")
	if err != nil {
		return FreshHost{}, err
	}
	host.IncusPresent = host.IncusPresent || incusPackages
	host.ZFSPresent = host.ZFSPresent || zfsPackages
	return host, nil
}

func freshPackagesPresent(ctx context.Context, names ...string) (bool, error) {
	if _, err := exec.LookPath("dpkg-query"); err != nil {
		return false, fmt.Errorf("Debian package state could not be verified: %w", err)
	}
	present := false
	for _, name := range names {
		command := exec.CommandContext(ctx, "dpkg-query", "-W", "-f=${Status}", name)
		command.Env = append(os.Environ(), "LC_ALL=C")
		output, err := command.CombinedOutput()
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 && strings.Contains(string(output), "no packages found matching") {
				continue
			}
			return false, fmt.Errorf("Debian package state could not be verified")
		}
		status := strings.TrimSpace(string(output))
		if status == "" {
			return false, fmt.Errorf("Debian package state could not be verified")
		}
		if status != "unknown ok not-installed" {
			present = true
		}
	}
	return present, nil
}

func freshLookPath(name string) (string, bool) {
	path, err := exec.LookPath(name)
	return path, err == nil
}

func freshHardwareLink(name string) bool {
	for _, prefix := range []string{"wwn-", "scsi-", "virtio-", "nvme-", "ata-"} {
		if strings.HasPrefix(name, prefix) && !strings.Contains(name, "-part") {
			return true
		}
	}
	return false
}

func freshOSRelease(data []byte) (string, string) {
	var id, version string
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok || (key != "ID" && key != "VERSION_ID") {
			continue
		}
		if strings.HasPrefix(value, `"`) {
			unquoted, err := strconv.Unquote(value)
			if err != nil {
				return "", ""
			}
			value = unquoted
		}
		if key == "ID" {
			id = value
		} else {
			version = value
		}
	}
	return id, version
}
