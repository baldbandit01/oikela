package managedhome

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// DebianPackagePlan is a read-only, host-bound preview. An install must
// recheck the host and package transaction against this digest before use.
type DebianPackagePlan struct {
	Role, MachineID, OSID, VersionID, Architecture, Kernel string
	Requested                                              []string
	Install                                                []DebianPackage
	Digest                                                 string
	Summary                                                string
}

type DebianPackage struct {
	Name, Version string
}

var debianKernelName = regexp.MustCompile(`^[A-Za-z0-9.+_-]+$`)
var debianPackageSpec = regexp.MustCompile(`^[A-Za-z0-9.+:~_-]+$`)

func DebianRequiredPackages(role, kernel string) ([]string, error) {
	if kernel == "" || !debianKernelName.MatchString(kernel) {
		return nil, fmt.Errorf("the kernel must be verified before package review")
	}
	switch role {
	case "compute-platform":
		return []string{"incus", "btrfs-progs", "dnsmasq-base"}, nil
	case "compute":
		return []string{"incus"}, nil
	case "compute-storage":
		return []string{"btrfs-progs"}, nil
	case "compute-network":
		return []string{"dnsmasq-base"}, nil
	case "storage":
		return []string{"linux-headers-" + kernel, "zfs-dkms", "zfsutils-linux", "zfs-zed"}, nil
	default:
		return nil, fmt.Errorf("select the fresh compute-platform, legacy compute stage or storage role")
	}
}

// ReviewDebianPackageInstall parses the proposed apt-get -s transaction. It
// refuses removals, upgrades and incomplete requested packages. It neither
// downloads nor installs packages, and does not prove repository authenticity.
func ReviewDebianPackageInstall(role, machineID, osID, version, architecture, kernel string, simulation []byte) (DebianPackagePlan, error) {
	if machineID == "" || osID != "debian" || version != "13" || architecture != "x86_64" {
		return DebianPackagePlan{}, fmt.Errorf("select a verified fresh Debian 13 machine")
	}
	requested, err := DebianRequiredPackages(role, kernel)
	if err != nil {
		return DebianPackagePlan{}, err
	}
	planned, err := parseDebianPackageChanges(simulation, true, nil)
	if err != nil {
		return DebianPackagePlan{}, err
	}
	seen := map[string]bool{}
	for _, item := range planned {
		seen[item.Name] = true
	}
	for _, name := range requested {
		if !seen[name] {
			return DebianPackagePlan{}, fmt.Errorf("a required platform package is unavailable")
		}
	}
	summary := fmt.Sprintf("Install %d Debian packages for the dedicated %s machine; no existing package may be removed or upgraded.", len(planned), role)
	if role == "compute-platform" {
		summary = fmt.Sprintf("Install %d Debian packages to prepare the dedicated compute machine for workloads, storage and private networking; no existing package may be removed or upgraded.", len(planned))
	} else if role == "compute-storage" {
		summary = fmt.Sprintf("Install %d Debian packages for workload storage on the same dedicated compute machine; no existing package may be removed or upgraded.", len(planned))
	} else if role == "compute-network" {
		summary = fmt.Sprintf("Install %d Debian packages for managed networking on the same dedicated compute machine; no existing package may be removed or upgraded.", len(planned))
	}
	plan := DebianPackagePlan{Role: role, MachineID: machineID, OSID: osID, VersionID: version, Architecture: architecture, Kernel: kernel, Requested: requested, Install: planned,
		Summary: summary}
	canonical, err := json.Marshal(plan)
	if err != nil {
		return DebianPackagePlan{}, err
	}
	sum := sha256.Sum256(canonical)
	plan.Digest = hex.EncodeToString(sum[:])
	return plan, nil
}

func parseDebianPackageChanges(simulation []byte, requireInstall bool, allowedConfigurations map[string]string) ([]DebianPackage, error) {
	var planned []DebianPackage
	seen := map[string]bool{}
	configured := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(string(simulation)))
	for scanner.Scan() {
		line := scanner.Text()
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if fields[0] == "Remv" || fields[0] == "Purg" || strings.Contains(line, "packages will be REMOVED") {
			return nil, fmt.Errorf("package preparation would remove existing software")
		}
		if fields[0] != "Inst" && fields[0] != "Conf" {
			continue
		}
		if len(fields) < 4 || !strings.HasPrefix(fields[2], "(") {
			return nil, fmt.Errorf("package preparation contains an ambiguous package action")
		}
		name, packageVersion := fields[1], strings.TrimPrefix(fields[2], "(")
		if !debianPackageSpec.MatchString(name) || !debianPackageSpec.MatchString(packageVersion) {
			return nil, fmt.Errorf("package preparation has an invalid package")
		}
		if fields[0] == "Inst" {
			if seen[name] {
				return nil, fmt.Errorf("package preparation contains a repeated install")
			}
			seen[name] = true
			planned = append(planned, DebianPackage{name, packageVersion})
		} else {
			if _, duplicate := configured[name]; duplicate {
				return nil, fmt.Errorf("package preparation contains a repeated configuration")
			}
			configured[name] = packageVersion
		}
	}
	if scanner.Err() != nil || (requireInstall && len(planned) == 0) {
		return nil, fmt.Errorf("package preparation could not be verified")
	}
	if allowedConfigurations == nil {
		allowedConfigurations = map[string]string{}
		for _, item := range planned {
			allowedConfigurations[item.Name] = item.Version
		}
	}
	for name, version := range configured {
		if allowedConfigurations[name] != version {
			return nil, fmt.Errorf("package preparation would configure an unreviewed package")
		}
	}
	return planned, nil
}
