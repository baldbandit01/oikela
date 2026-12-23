//go:build linux

// Command oikela-packages previews the Debian packages needed for a dedicated
// Oikela host. It does not install packages.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"oikela/internal/managedhome"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "oikela-packages:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] != "preview" {
		return fmt.Errorf("usage: oikela-packages preview --role compute|storage")
	}
	flags := flag.NewFlagSet("preview", flag.ContinueOnError)
	role := flags.String("role", "", "compute or storage host")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected preview arguments")
	}
	kernelOutput, err := exec.CommandContext(ctx, "uname", "-r").Output()
	if err != nil {
		return fmt.Errorf("kernel version could not be verified: %w", err)
	}
	kernel := strings.TrimSpace(string(kernelOutput))
	requested, err := managedhome.DebianRequiredPackages(*role, kernel)
	if err != nil {
		return err
	}
	machineID, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		return fmt.Errorf("machine identity could not be verified: %w", err)
	}
	osRelease, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return fmt.Errorf("operating system could not be verified: %w", err)
	}
	var osID, version string
	for _, line := range strings.Split(string(osRelease), "\n") {
		if strings.HasPrefix(line, "ID=") {
			osID = strings.Trim(strings.TrimPrefix(line, "ID="), `"`)
		} else if strings.HasPrefix(line, "VERSION_ID=") {
			version = strings.Trim(strings.TrimPrefix(line, "VERSION_ID="), `"`)
		}
	}
	architecture := runtime.GOARCH
	if architecture == "amd64" {
		architecture = "x86_64"
	}
	simulation, err := exec.CommandContext(ctx, "apt-get", append([]string{"-s", "-y", "--no-install-recommends", "install"}, requested...)...).Output()
	if err != nil {
		return fmt.Errorf("package transaction could not be simulated: %w", err)
	}
	plan, err := managedhome.ReviewDebianPackageInstall(*role, strings.TrimSpace(string(machineID)), osID, version, architecture, kernel, simulation)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(plan)
}
