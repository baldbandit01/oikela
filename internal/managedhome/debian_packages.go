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
	case "compute":
		return []string{"incus"}, nil
	case "storage":
		return []string{"linux-headers-" + kernel, "zfs-dkms", "zfsutils-linux", "zfs-zed"}, nil
	default:
		return nil, fmt.Errorf("select the compute or storage role")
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
	planned, err := parseDebianPackageChanges(simulation, true)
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
	plan := DebianPackagePlan{Role: role, MachineID: machineID, OSID: osID, VersionID: version, Architecture: architecture, Kernel: kernel, Requested: requested, Install: planned,
		Summary: fmt.Sprintf("Install %d Debian packages for the dedicated %s machine; no existing package may be removed or upgraded.", len(planned), role)}
	canonical, err := json.Marshal(plan)
	if err != nil {
		return DebianPackagePlan{}, err
	}
	sum := sha256.Sum256(canonical)
	plan.Digest = hex.EncodeToString(sum[:])
	return plan, nil
}

func parseDebianPackageChanges(simulation []byte, requireInstall bool) ([]DebianPackage, error) {
	var planned []DebianPackage
	seen := map[string]bool{}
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
		if fields[0] != "Inst" {
			continue
		}
		if len(fields) < 4 || !strings.HasPrefix(fields[2], "(") || seen[fields[1]] {
			return nil, fmt.Errorf("package preparation contains an upgrade or ambiguous package")
		}
		name, packageVersion := fields[1], strings.TrimPrefix(fields[2], "(")
		if !debianPackageSpec.MatchString(name) || !debianPackageSpec.MatchString(packageVersion) {
			return nil, fmt.Errorf("package preparation has an invalid package")
		}
		seen[name] = true
		planned = append(planned, DebianPackage{name, packageVersion})
	}
	if scanner.Err() != nil || (requireInstall && len(planned) == 0) {
		return nil, fmt.Errorf("package preparation could not be verified")
	}
	return planned, nil
}
