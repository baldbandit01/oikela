//go:build linux

package managedhome

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// LocalDebianPackageAgent uses Debian's configured package manager on the
// selected host. It has no remote access or authority of its own.
type LocalDebianPackageAgent struct{}

func (LocalDebianPackageAgent) Identity(ctx context.Context) (DebianHostIdentity, error) {
	machineID, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return DebianHostIdentity{}, fmt.Errorf("machine identity could not be read: %w", err)
	}
	osRelease, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return DebianHostIdentity{}, fmt.Errorf("operating system could not be read: %w", err)
	}
	kernel, err := exec.CommandContext(ctx, "uname", "-r").Output()
	if err != nil {
		return DebianHostIdentity{}, fmt.Errorf("kernel identity could not be read: %w", err)
	}
	architecture := runtime.GOARCH
	if architecture == "amd64" {
		architecture = "x86_64"
	}
	identity := DebianHostIdentity{MachineID: strings.TrimSpace(string(machineID)), Architecture: architecture, Kernel: strings.TrimSpace(string(kernel))}
	for _, line := range strings.Split(string(osRelease), "\n") {
		if strings.HasPrefix(line, "ID=") {
			identity.OSID = strings.Trim(strings.TrimPrefix(line, "ID="), `"`)
		} else if strings.HasPrefix(line, "VERSION_ID=") {
			identity.VersionID = strings.Trim(strings.TrimPrefix(line, "VERSION_ID="), `"`)
		}
	}
	if identity.MachineID == "" || identity.OSID == "" || identity.VersionID == "" || identity.Kernel == "" {
		return DebianHostIdentity{}, fmt.Errorf("host identity is incomplete")
	}
	return identity, nil
}

func (LocalDebianPackageAgent) Simulate(ctx context.Context, packages []string) ([]byte, error) {
	return exec.CommandContext(ctx, "apt-get", append([]string{"-s", "-y", "--no-install-recommends", "install"}, packages...)...).Output()
}

func (LocalDebianPackageAgent) Installed(ctx context.Context, name string) (string, bool, error) {
	if !debianPackageSpec.MatchString(name) {
		return "", false, fmt.Errorf("invalid package name")
	}
	output, err := exec.CommandContext(ctx, "dpkg-query", "-W", "-f=${Status}\t${Version}", name).Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return "", false, nil
		}
		return "", false, fmt.Errorf("package state could not be checked")
	}
	return parseDebianInstalledState(output)
}

func parseDebianInstalledState(output []byte) (string, bool, error) {
	status, version, ok := strings.Cut(strings.TrimRight(string(output), "\r\n"), "\t")
	if !ok {
		return "", false, fmt.Errorf("package state is ambiguous")
	}
	if status == "unknown ok not-installed" || status == "deinstall ok config-files" {
		return "", false, nil
	}
	if status != "install ok installed" || !debianPackageSpec.MatchString(version) {
		return "", false, fmt.Errorf("package state is ambiguous")
	}
	return version, true, nil
}

func (LocalDebianPackageAgent) Install(ctx context.Context, packages []string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("package installation requires scoped administrator access")
	}
	command := exec.CommandContext(ctx, "apt-get", append([]string{"-y", "--no-remove", "--no-install-recommends", "install"}, packages...)...)
	command.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	if err := command.Run(); err != nil {
		return fmt.Errorf("Debian package manager stopped: %w", err)
	}
	return nil
}
