package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
	"oikela/internal/proxmox"
)

type freshEnrollment struct {
	Plan                           proxmox.WorkloadPlan
	ISOStorage                     string `json:",omitempty"`
	ProviderCA                     []byte `json:",omitempty"`
	Approval, Phase, Task, HostKey string
}

type enrollmentPrompt struct {
	in         *bufio.Reader
	terminal   *os.File
	out        io.Writer
	isoStorage string
}

func (p enrollmentPrompt) ask(message, fallback string) (string, error) {
	fmt.Fprint(p.out, message)
	if fallback != "" {
		fmt.Fprintf(p.out, " [%s]", fallback)
	}
	fmt.Fprint(p.out, ": ")
	text, err := p.in.ReadString('\n')
	if err != nil {
		return "", err
	}
	if value := strings.TrimSpace(text); value != "" {
		return value, nil
	}
	return fallback, nil
}

func (p enrollmentPrompt) choose(message string, choices []string) (string, error) {
	if len(choices) == 0 {
		return "", fmt.Errorf("Proxmox has no eligible options for %s", message)
	}
	if len(choices) == 1 {
		fmt.Fprintf(p.out, "%s: %s\n", message, choices[0])
		return choices[0], nil
	}
	fmt.Fprintln(p.out, message)
	for i, choice := range choices {
		fmt.Fprintf(p.out, "  %d. %s\n", i+1, choice)
	}
	for {
		value, err := p.ask("Choose a number", "")
		if err != nil {
			return "", err
		}
		i, err := strconv.Atoi(value)
		if err == nil && i >= 1 && i <= len(choices) {
			return choices[i-1], nil
		}
		fmt.Fprintln(p.out, "Enter one of the numbers shown.")
	}
}

func (p enrollmentPrompt) chooseStorage(purpose string, options []proxmox.NodeStorage, optional bool) (string, error) {
	if len(options) == 0 {
		if optional {
			fmt.Fprintf(p.out, "%s: no compatible storage is visible. You can continue.\n", purpose)
			return "", nil
		}
		return "", fmt.Errorf("no eligible storage for %s on this host", purpose)
	}
	fmt.Fprintf(p.out, "%s. Recommended: %s, with the most free space of the compatible choices.\n", purpose, options[0].ID)
	for index, store := range options {
		fmt.Fprintf(p.out, "  %d. %s (%s)\n", index+1, store.ID, store.FreeSpace())
	}
	if optional {
		fmt.Fprintln(p.out, "  0. Choose later")
	}
	for {
		answer, err := p.ask("Accept the recommendation or enter another number", "1")
		if err != nil {
			return "", err
		}
		index, err := strconv.Atoi(answer)
		if err == nil && index == 0 && optional {
			return "", nil
		}
		if err == nil && index > 0 && index <= len(options) {
			return options[index-1].ID, nil
		}
		fmt.Fprintln(p.out, "Enter one of the numbers shown.")
	}
}

func (p enrollmentPrompt) provider(ctx context.Context, origin string, ca []byte) (*proxmox.Reader, error) {
	username, err := p.ask("Proxmox administrator username, including realm (or type token)", "root@pam")
	if err != nil {
		return nil, err
	}
	label := "Proxmox password"
	if username == "token" {
		label = "Temporary Proxmox API token (user@realm!token=secret)"
	}
	fmt.Fprint(p.out, label+": ")
	credential, err := term.ReadPassword(int(p.terminal.Fd()))
	fmt.Fprintln(p.out)
	if err != nil {
		return nil, fmt.Errorf("enter the provider credential in an interactive terminal: %w", err)
	}
	if username == "token" {
		return proxmox.NewReader(origin, strings.TrimSpace(string(credential)), ca)
	}
	return proxmox.OpenEnrollmentSessionWithCA(ctx, origin, username, string(credential), ca)
}

func (p *enrollmentPrompt) plan(ctx context.Context, api *proxmox.Reader, origin string) (proxmox.WorkloadPlan, error) {
	plan := proxmox.WorkloadPlan{Origin: origin, Kind: "qemu", Zone: "controller", Operator: "oikela", Name: "oikela-controller", Boot: true, Controller: true, AutoBoot: true}
	nodes, err := api.OnlineNodes(ctx)
	if err != nil {
		return plan, err
	}
	plan.Node, err = p.choose("Where should Oikela run?", nodes)
	if err != nil {
		return plan, err
	}
	stores, err := api.NodeStorage(ctx, plan.Node)
	if err != nil {
		return plan, err
	}
	storage := proxmox.RecommendStorage(stores)
	if len(storage.Images) == 0 {
		return plan, fmt.Errorf("no image staging storage is available on %s. Ask the infrastructure owner to enable an import-only file datastore", plan.Node)
	}
	plan.Storage, err = p.chooseStorage("Storage for the controller disk", storage.Disks, false)
	if err != nil {
		return plan, err
	}
	plan.ImageStorage, err = p.chooseStorage("Storage for verified installer images", storage.Images, false)
	if err != nil {
		return plan, err
	}
	p.isoStorage, err = p.chooseStorage("Storage preference for future ISOs", storage.ISOs, true)
	if err != nil {
		return plan, err
	}
	networks, err := api.GuestNetworks(ctx, plan.Node)
	if err != nil {
		return plan, err
	}
	var choices []string
	for _, network := range networks {
		choices = append(choices, network.Zone+"/"+network.Bridge)
	}
	choice, err := p.choose("Network the controller should join", choices)
	if err != nil {
		return plan, err
	}
	plan.Zone, plan.Bridge, _ = strings.Cut(choice, "/")
	plan.VMID, err = api.NextVMID(ctx)
	if err != nil {
		return plan, err
	}
	network, gateway := api.NetworkDefaults(ctx, plan.Node, proxmox.GuestNetwork{Zone: plan.Zone, Bridge: plan.Bridge})
	fmt.Fprintln(p.out, "Use a static address reserved for Oikela on this network. Your infrastructure owner can provide it.")
	addressPrompt := "Reserved controller IPv4 address with prefix, for example 192.0.2.21/24"
	if network != "" {
		addressPrompt = "Reserved controller IP on " + network
	}
	address, err := p.ask(addressPrompt, "")
	if err != nil {
		return plan, err
	}
	if ip, parseErr := netip.ParseAddr(address); parseErr == nil && network != "" {
		subnet, _ := netip.ParsePrefix(network)
		if subnet.Contains(ip) {
			address = netip.PrefixFrom(ip, subnet.Bits()).String()
		}
	}
	prefix, err := netip.ParsePrefix(address)
	if err != nil || !prefix.Addr().Is4() {
		return plan, fmt.Errorf("enter a reserved IPv4 address and prefix")
	}
	plan.Gateway, err = p.ask("Network gateway IPv4 address", gateway)
	if err != nil {
		return plan, err
	}
	used, err := api.VMAllocations(ctx, plan.VMID)
	if err != nil {
		return plan, err
	}
	plan.Address, err = proxmox.SelectStaticIPv4(prefix.Masked().String(), plan.Gateway, prefix.Addr().String(), "", used)
	if err != nil {
		return plan, err
	}
	plan.ImageURL, plan.ImageChecksum, err = proxmox.ResolveDebianVM(ctx)
	return plan, err
}

func freshController(ctx context.Context, resume string, input *os.File, out io.Writer, ca []byte, trustedHostKey string, sshForwardPort int, storage *proxmox.EnrollmentPreferences) (string, []string, error) {
	if resume != "" {
		return connectFreshController(ctx, resume, input, out, trustedHostKey, sshForwardPort, storage)
	}
	if !term.IsTerminal(int(input.Fd())) {
		return "", nil, fmt.Errorf("run fresh enrollment in an interactive terminal")
	}
	prompt := enrollmentPrompt{in: bufio.NewReader(input), terminal: input, out: out}
	origin, err := prompt.ask("Proxmox HTTPS address", "")
	if err != nil {
		return "", nil, err
	}
	origin, err = proxmox.EnrollmentOrigin(origin)
	if err != nil {
		return "", nil, err
	}
	api, err := prompt.provider(ctx, origin, ca)
	if err != nil {
		return "", nil, err
	}
	plan, err := prompt.plan(ctx, api, origin)
	if err != nil {
		return "", nil, err
	}
	fmt.Fprintf(out, "\nReview your controller\n  Node: %s\n  VM: %s (%d)\n  Address: %s via %s\n  Network: %s\n  Disk storage: %s\n  Image staging: %s\n  Debian image: %s\n  SHA-512: %s\n",
		plan.Node, plan.Name, plan.VMID, plan.Address, plan.Gateway, plan.Bridge, plan.Storage, plan.ImageStorage, plan.ImageURL, plan.ImageChecksum)
	isoSummary := prompt.isoStorage
	if isoSummary == "" {
		isoSummary = "Choose later"
	}
	fmt.Fprintf(out, "  Future ISOs: %s\n", isoSummary)
	fmt.Fprintln(out, "  Start the controller automatically when this host starts")
	answer, err := prompt.ask("Create the controller VM? Type yes to continue", "no")
	if err != nil {
		return "", nil, err
	}
	if answer != "yes" {
		return "", nil, fmt.Errorf("controller creation was declined")
	}
	directory, record, err := prepareFreshController(ctx, plan, prompt.isoStorage, ca)
	if err != nil {
		return "", nil, err
	}
	fmt.Fprintf(out, "Enrollment record: %s\n", directory)
	err = api.RunNativeVM(ctx, record.Plan, record.Approval, directory, func(phase, task, hostKey string) error {
		if phase == "creating" {
			if err := api.CheckVacantVM(ctx, record.Plan.VMID); err != nil {
				return err
			}
			if err := api.CheckVMAllocation(ctx, record.Plan); err != nil {
				return err
			}
		}
		record.Phase = phase
		if task != "" {
			record.Task = task
		}
		if hostKey != "" {
			record.HostKey = hostKey
		}
		if err := saveFreshRecord(directory, record); err != nil {
			return err
		}
		labels := map[string]string{
			"verifying-image":    "Checking the Debian image",
			"uploading":          "Sending the verified image to Proxmox",
			"waiting-upload":     "Waiting for Proxmox to finish staging the image",
			"creating":           "Creating the controller VM",
			"waiting-create":     "Waiting for the VM disk and configuration",
			"starting":           "Starting the controller VM",
			"capturing-host-key": "Verifying the controller identity through the Proxmox console",
			"verifying-guest":    "Controller identity verified",
		}
		fmt.Fprintln(out, labels[phase])
		return nil
	})
	if err != nil {
		if record.Phase == "capturing-host-key" {
			return "", nil, fmt.Errorf("Proxmox accepted the start request for controller VM %d, but Oikela could not establish its SSH identity. Keep the VM and enrollment record %s for recovery: %w", record.Plan.VMID, directory, err)
		}
		return "", nil, fmt.Errorf("controller creation could not be confirmed. Review %s and the last Proxmox task before retrying: %w", directory, err)
	}
	return connectFreshController(ctx, directory, input, out, "", sshForwardPort, storage)
}

func prepareFreshController(ctx context.Context, plan proxmox.WorkloadPlan, isoStorage string, ca []byte) (string, freshEnrollment, error) {
	ca, err := proxmox.PublicProviderCA(ca)
	if err != nil {
		return "", freshEnrollment{}, err
	}
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", freshEnrollment{}, err
	}
	plan.OperationID = hex.EncodeToString(id[:])
	config, err := os.UserConfigDir()
	if err != nil {
		return "", freshEnrollment{}, err
	}
	parent := filepath.Join(config, "oikela", "enrollments")
	if err := os.MkdirAll(parent, 0700); err != nil {
		return "", freshEnrollment{}, err
	}
	dir, err := os.MkdirTemp(parent, "controller-")
	if err != nil {
		return "", freshEnrollment{}, err
	}
	if err := protectEnrollmentDirectory(dir); err != nil {
		return "", freshEnrollment{}, fmt.Errorf("protect enrollment directory: %w", err)
	}
	key := filepath.Join(dir, "controller-key")
	if err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "oikela-enrollment", "-f", key).Run(); err != nil {
		return "", freshEnrollment{}, fmt.Errorf("could not generate the controller connection key with ssh-keygen: %w", err)
	}
	data, err := os.ReadFile(key + ".pub")
	if err != nil {
		return "", freshEnrollment{}, err
	}
	fields := strings.Fields(string(data))
	if len(fields) < 2 {
		return "", freshEnrollment{}, fmt.Errorf("invalid generated SSH public key")
	}
	plan.PublicKey = strings.Join(fields[:2], " ")
	review, err := plan.Review()
	if err != nil {
		return "", freshEnrollment{}, err
	}
	record := freshEnrollment{Plan: plan, ISOStorage: isoStorage, ProviderCA: ca, Approval: review.Digest, Phase: "approved"}
	return dir, record, saveFreshRecord(dir, record)
}

func saveFreshRecord(dir string, record freshEnrollment) error {
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".record-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	for _, err := range []error{writeErr, syncErr, closeErr} {
		if err != nil {
			return err
		}
	}
	return replaceEnrollmentRecord(file.Name(), filepath.Join(dir, "enrollment.json"), dir)
}

func connectFreshController(ctx context.Context, dir string, input *os.File, out io.Writer, trustedHostKey string, sshForwardPort int, storage *proxmox.EnrollmentPreferences) (string, []string, error) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || !privateEnrollmentDirectory(info, dir) {
		return "", nil, fmt.Errorf("use the private controller enrollment directory")
	}
	data, err := os.ReadFile(filepath.Join(dir, "enrollment.json"))
	if err != nil {
		return "", nil, err
	}
	var record freshEnrollment
	if err := json.Unmarshal(data, &record); err != nil {
		return "", nil, err
	}
	record.ProviderCA, err = proxmox.PublicProviderCA(record.ProviderCA)
	if err != nil {
		return "", nil, err
	}
	review, err := record.Plan.Review()
	if err != nil || review.Digest != record.Approval || !record.Plan.Controller {
		return "", nil, fmt.Errorf("enrollment record does not match an approved controller plan")
	}
	if trustedHostKey != "" && (record.Phase != "capturing-host-key" || record.HostKey != "") {
		return "", nil, fmt.Errorf("the enrollment is not waiting for a host key")
	}
	if record.Phase == "capturing-host-key" && record.HostKey == "" {
		if !term.IsTerminal(int(input.Fd())) {
			return "", nil, fmt.Errorf("resume console verification in an interactive terminal")
		}
		var trustedKey string
		if trustedHostKey != "" {
			file, err := os.Open(trustedHostKey)
			if err != nil {
				return "", nil, err
			}
			defer file.Close()
			data, err := io.ReadAll(io.LimitReader(file, 4097))
			trustedKey = strings.TrimSpace(string(data))
			if err != nil || trustedKey == "" || len(data) > 4096 {
				return "", nil, fmt.Errorf("could not read a single trusted public host key")
			}
		}
		fmt.Fprintf(out, "Recovering enrollment for controller VM %d at %s.\n", record.Plan.VMID, record.Plan.Origin)
		prompt := enrollmentPrompt{in: bufio.NewReader(input), terminal: input, out: out}
		api, err := prompt.provider(ctx, record.Plan.Origin, record.ProviderCA)
		if err != nil {
			return "", nil, err
		}
		record.HostKey, err = api.RecoverControllerHostKey(ctx, record.Plan, record.Approval, record.Task, trustedKey, func(message string) { fmt.Fprintln(out, message) })
		if err != nil {
			return "", nil, fmt.Errorf("could not recover the trusted controller host key: %w", err)
		}
		record.Phase = "verifying-guest"
		if trustedHostKey == "" {
			if err := saveFreshRecord(dir, record); err != nil {
				return "", nil, err
			}
		}
	}
	fields := strings.Fields(record.HostKey)
	if record.Phase != "verifying-guest" || len(fields) != 2 || fields[0] != "ssh-ed25519" {
		return "", nil, fmt.Errorf("enrollment has no confirmed controller host key. Review the saved provider task")
	}
	address, _ := netip.ParsePrefix(record.Plan.Address)
	pin := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(pin, []byte(address.Addr().String()+" "+strings.Join(fields, " ")+"\n"), 0600); err != nil {
		return "", nil, err
	}
	config := filepath.Join(dir, "ssh_config")
	if err := os.WriteFile(config, nil, 0600); err != nil {
		return "", nil, err
	}
	// OpenSSH parses -o arguments as config lines, so quote paths containing spaces.
	pinnedFile := strconv.Quote(filepath.ToSlash(pin))
	options := []string{"-F", config, "-i", filepath.Join(dir, "controller-key"),
		"-o", "IdentityAgent=none", "-o", "IdentitiesOnly=yes", "-o", "UserKnownHostsFile=" + pinnedFile,
		"-o", "GlobalKnownHostsFile=" + pinnedFile, "-o", "HostKeyAlgorithms=ssh-ed25519"}
	target := record.Plan.Operator + "@" + address.Addr().String()
	if sshForwardPort != 0 {
		options = append(options, "-o", "HostName=127.0.0.1", "-p", strconv.Itoa(sshForwardPort),
			"-o", "HostKeyAlias="+address.Addr().String())
		fmt.Fprintf(out, "Using the local SSH forward on 127.0.0.1:%d for %s.\n", sshForwardPort, address.Addr())
	}
	if err := verifyGuestReadiness(ctx, out, target, options, record.Plan); err != nil {
		return "", nil, err
	}
	if trustedHostKey != "" {
		if err := saveFreshRecord(dir, record); err != nil {
			return "", nil, err
		}
	}
	*storage = proxmox.EnrollmentPreferences{
		EnrollmentTarget: proxmox.EnrollmentTarget{Origin: record.Plan.Origin, Node: record.Plan.Node,
			DiskStorage: record.Plan.Storage, ImageStorage: record.Plan.ImageStorage, ISOStorage: record.ISOStorage,
			Zone: record.Plan.Zone, Bridge: record.Plan.Bridge},
		ProviderCA: record.ProviderCA,
		Network:    &proxmox.NetworkDetails{CIDR: address.Masked().String(), Gateway: record.Plan.Gateway},
	}
	return target, options, nil
}

func verifyGuestReadiness(ctx context.Context, out io.Writer, target string, options []string, plan proxmox.WorkloadPlan) error {
	wait, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	start := time.Now()
	nextUpdate := start.Add(15 * time.Second)
	fmt.Fprintln(out, "Connecting to the controller over SSH and checking its host key. Timeout: five minutes.")
	for {
		result, err := controllerSSH(wait, options, "--", target, "true").CombinedOutput()
		if err == nil {
			break
		}
		message := string(result)
		switch {
		case strings.Contains(message, "REMOTE HOST IDENTIFICATION HAS CHANGED") || strings.Contains(message, "Host key verification failed"):
			return fmt.Errorf("controller SSH host key did not match the verified public key")
		case strings.Contains(message, "Permission denied") && strings.Contains(message, "publickey"):
			return fmt.Errorf("the controller rejected the saved enrollment SSH key")
		}
		if _, ok := err.(*exec.ExitError); !ok && wait.Err() == nil {
			return fmt.Errorf("could not start the local SSH client: %w", err)
		}
		if time.Now().After(nextUpdate) {
			fmt.Fprintf(out, "Still waiting for trusted SSH access (%s elapsed).\n", time.Since(start).Round(time.Second))
			nextUpdate = time.Now().Add(15 * time.Second)
		}
		select {
		case <-wait.Done():
			return fmt.Errorf("trusted SSH access timed out; check the route to the private guest or use --ssh-forward-port")
		case <-time.After(time.Second):
		}
	}
	fmt.Fprintln(out, "SSH host key verified and operator authenticated.")
	fmt.Fprintln(out, "Checking Cloud-Init.")
	status, err := controllerSSH(wait, options, "--", target, proxmox.CloudInitStatus).Output()
	if err != nil {
		return fmt.Errorf("could not read guest Cloud-Init status: %w", err)
	}
	if err := proxmox.VerifyCloudInit(status); err != nil {
		return err
	}
	verify := `echo 'Checking the guest hostname.'
test "$(hostname)" = ` + shellQuote(plan.Name) + ` || exit 22
echo 'Checking the static IPv4 address and gateway.'
ip -4 -o addr show scope global | awk '{print $4}' | grep -Fxq ` + shellQuote(plan.Address) + ` || exit 23
ip -4 route show default | awk '{print $3}' | grep -Fxq ` + shellQuote(plan.Gateway) + ` || exit 24
echo 'Checking non-interactive operator sudo.'
sudo -n true 2>/dev/null || exit 25`
	command := controllerSSH(wait, options, "--", target, verify)
	command.Stdout = out
	if err := command.Run(); err != nil {
		if wait.Err() != nil {
			return fmt.Errorf("timed out waiting for guest readiness after SSH verification")
		}
		if exit, ok := err.(*exec.ExitError); ok {
			switch exit.ExitCode() {
			case 21:
				return fmt.Errorf("guest Cloud-Init did not complete cleanly")
			case 22:
				return fmt.Errorf("guest hostname does not match the enrollment plan")
			case 23:
				return fmt.Errorf("guest static IPv4 address does not match the enrollment plan")
			case 24:
				return fmt.Errorf("guest IPv4 gateway does not match the enrollment plan")
			case 25:
				return fmt.Errorf("guest operator could not run non-interactive sudo")
			}
		}
		return fmt.Errorf("guest readiness checks ended before completion: %w", err)
	}
	return nil
}
