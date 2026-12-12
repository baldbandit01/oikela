//go:build !windows && oikela_lab

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"oikela/internal/proxmox"
)

type installSite struct {
	Target       proxmox.WorkloadPlan `json:"target"`
	Network      string               `json:"network"`
	Reserved     []string             `json:"reserved_ipv4"`
	Controller   string               `json:"controller_ssh"`
	ControllerCA string               `json:"controller_ca_file,omitempty"`
}

type installRecord struct {
	Site  installSite          `json:"site"`
	Plan  proxmox.WorkloadPlan `json:"plan"`
	Phase string               `json:"phase"`
}

type hostInstaller struct {
	dir, helpers, binary string
	input                *bufio.Reader
	events               *json.Encoder
	log                  io.Writer
}

func runInstallerHost(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("install-host", flag.ContinueOnError)
	config := flags.String("config", "", "root-owned site profile")
	recoverStopped := flags.Bool("recover-stopped", false, "start an independently reconciled stopped guest")
	recoverAbsent := flags.Bool("recover-absent", false, "retry after independently reconciling a missing guest")
	recoverRunning := flags.Bool("recover-running", false, "verify a reconciled running guest")
	recoveredKey := flags.String("recovered-host-key", "", "VM host public key from the trusted guest console")
	cleanup := flags.Bool("cleanup", false, "revoke and unstage confirmed temporary resources")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if os.Geteuid() != 0 || !filepath.IsAbs(*config) || flags.NArg() != 0 || mutuallyExclusive(*recoverStopped, *recoverRunning, *recoverAbsent, *cleanup) ||
		(*recoveredKey != "" && (!*recoverRunning || !filepath.IsAbs(*recoveredKey))) {
		return fmt.Errorf("installer host requires root, an absolute config path, and at most one recovery action")
	}
	var site installSite
	if err := loadInstallJSON(*config, &site); err != nil {
		return err
	}
	hostname, err := os.Hostname()
	if err != nil || strings.SplitN(hostname, ".", 2)[0] != site.Target.Node {
		return fmt.Errorf("run the privileged installer on the selected Proxmox node")
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	host := hostInstaller{"/var/lib/oikela/install", "/usr/local/lib/oikela", binary,
		bufio.NewReader(os.Stdin), json.NewEncoder(os.Stdout), os.Stderr}
	mode := ""
	switch {
	case *recoverStopped:
		mode = "stopped"
	case *recoverRunning:
		mode = "running"
	case *recoverAbsent:
		mode = "absent"
	case *cleanup:
		mode = "cleanup"
	}
	return host.run(ctx, site, mode, *recoveredKey)
}

func loadInstallJSON(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	decoder := json.NewDecoder(io.LimitReader(f, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("unexpected data in %s", path)
	}
	return nil
}

func saveInstallFile(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".install-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (h hostInstaller) command(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if name == "python3" {
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 5 * time.Second
	}
	cmd.Stderr = h.log
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s failed: %w", name, err)
	}
	return out, nil
}

func (h hostInstaller) run(ctx context.Context, site installSite, mode, recoveredKey string) error {
	if !sshTarget.MatchString(site.Controller) || site.Target.Operator == "root" ||
		site.Target.VMID < 9900 || site.Target.VMID > 9999 ||
		(site.Target.Kind != "qemu" && site.Target.Kind != "lxc") ||
		site.Target.Address != "" || site.Target.ImageURL != "" || site.Target.ImageChecksum != "" {
		return fmt.Errorf("invalid installer target; supply controller SSH alias, non-root operator, guest ID and kind; installer selects address and image")
	}
	if err := os.MkdirAll(h.dir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(h.dir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("another installer operation holds the host lock: %w", err)
	}
	job := filepath.Join(h.dir, fmt.Sprint(site.Target.VMID))
	stateFile := filepath.Join(job, "state.json")
	var record installRecord
	if err := loadInstallJSON(stateFile, &record); errors.Is(err, os.ErrNotExist) {
		if mode != "" {
			return fmt.Errorf("no saved installer operation for guest %d", site.Target.VMID)
		}
		plan, err := h.prepare(ctx, site)
		if err != nil {
			return err
		}
		record = installRecord{Site: site, Plan: plan, Phase: "reviewed"}
	} else if err != nil {
		return err
	} else {
		previous, _ := json.Marshal(record.Site)
		current, _ := json.Marshal(site)
		if !bytes.Equal(previous, current) {
			return fmt.Errorf("site profile differs from saved operation %s", stateFile)
		}
	}
	p := record.Plan
	review, err := p.Review()
	if err != nil {
		return err
	}
	fmt.Fprintf(h.log, "Guest %d, phase %s, controller %s, recovery record %s\n", p.VMID, record.Phase, site.Controller, stateFile)
	if mode != "" {
		fmt.Fprintf(h.log, "Requested action %s. Reconcile the target and provider tasks before approval.\n", mode)
	}
	if p.Kind == "lxc" && mode != "cleanup" {
		fmt.Fprintln(h.log, "The trusted container console will configure the non-root operator and may install sudo and OpenSSH from Debian repositories.")
	}
	if err := h.events.Encode(installEvent{Review: &review}); err != nil {
		return err
	}
	if err := h.expect(review.Digest); err != nil {
		return err
	}

	if err := os.MkdirAll(job, 0700); err != nil {
		return err
	}
	savePhase := func(phase string) error {
		record.Phase = phase
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		return saveInstallFile(stateFile, data)
	}
	if err := savePhase(record.Phase); err != nil {
		return err
	}
	planFile := filepath.Join(job, "plan.json")
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := saveInstallFile(planFile, data); err != nil {
		return err
	}
	credential := filepath.Join(job, "credential")
	common := []string{"--binary", h.binary, "--plan", planFile, "--approve", review.Digest}
	helper := func(name string, options ...string) error {
		argv := append([]string{filepath.Join(h.helpers, name)}, common...)
		_, err := h.command(ctx, "python3", append(argv, options...)...)
		return err
	}
	image := func(options ...string) error { return helper("workload-image.py", options...) }
	enrollment := func(options ...string) error {
		return helper("enroll-workload.py", append([]string{"--credential-file", credential}, options...)...)
	}
	revoke := func() error {
		if _, err := os.Stat(credential); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		return enrollment("--revoke")
	}
	clean := func() error {
		if err := revoke(); err != nil {
			return err
		}
		return image("--remove-staged")
	}

	if mode == "cleanup" {
		switch record.Phase {
		case "staged", "enrolled", "submitted", "booted", "verified":
			if err := clean(); err != nil {
				return err
			}
			if err := savePhase("cleaned"); err != nil {
				return err
			}
		case "complete", "cleaned", "reviewed":
		default:
			return fmt.Errorf("stage ownership is uncertain; inspect %s and the staging volume", job)
		}
		return h.events.Encode(installEvent{Done: true})
	}
	if record.Phase == "complete" {
		return h.events.Encode(installEvent{Done: true})
	}
	if mode == "absent" {
		if record.Phase != "submitted" && record.Phase != "cleaned" {
			return fmt.Errorf("absent recovery requires a submitted or cleaned operation")
		}
		if err := h.checkAllocation(ctx, site, p.Address, p.VMID); err != nil {
			return err
		}
		next := "enrolled"
		if record.Phase == "cleaned" {
			next = "reviewed"
		}
		if err := savePhase(next); err != nil {
			return err
		}
		mode = ""
	}
	if mode != "" && record.Phase != "submitted" {
		return fmt.Errorf("provider recovery requires a previously submitted operation")
	}
	if record.Phase == "reviewed" {
		if err := h.checkAllocation(ctx, site, p.Address, p.VMID); err != nil {
			return err
		}
		if err := image("--assert-absent"); err != nil {
			return err
		}
		if err := savePhase("staging"); err != nil {
			return err
		}
		if err := image(); err != nil {
			return fmt.Errorf("staging interrupted; inspect the volume before retry: %w", err)
		}
		if err := savePhase("staged"); err != nil {
			return err
		}
	}
	if record.Phase == "staging" {
		if err := h.checkAllocation(ctx, site, p.Address, p.VMID); err != nil {
			return err
		}
		// Resume a published, checksum-matching volume. A missing volume may
		// be downloaded again, using the pinned publisher metadata.
		if err := image("--resume-staged"); err != nil {
			return err
		}
		if err := savePhase("staged"); err != nil {
			return err
		}
	}
	if record.Phase == "staged" {
		if err := h.checkAllocation(ctx, site, p.Address, p.VMID); err != nil {
			return err
		}
		if _, err := os.Stat(credential); errors.Is(err, os.ErrNotExist) {
			if err := enrollment(); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if err := savePhase("enrolled"); err != nil {
			return err
		}
	}
	if record.Phase == "submitted" && mode == "" {
		return fmt.Errorf("provider operation uncertain; inspect guest and task history before using --recover-stopped, --recover-running, --recover-absent or --cleanup")
	}
	if record.Phase == "enrolled" || record.Phase == "submitted" {
		if record.Phase == "enrolled" {
			if err := h.checkAllocation(ctx, site, p.Address, p.VMID); err != nil {
				return err
			}
		}
		if err := image("--verify-staged"); err != nil {
			return err
		}
		token, err := readInstallCredential(credential, p.VMID)
		if err != nil {
			return err
		}
		if err := savePhase("submitted"); err != nil {
			return err
		}
		if mode == "" {
			mode = "create"
		}
		if err := h.provision(ctx, record, review.Digest, token, job, mode); err != nil {
			return err
		}
		if recoveredKey != "" {
			if p.Kind != "qemu" {
				return fmt.Errorf("container host keys are read through pct")
			}
			raw, err := os.ReadFile(recoveredKey)
			if err != nil {
				return err
			}
			key, err := parseInstallHostKey(string(raw))
			if err != nil {
				return err
			}
			if err := saveInstallFile(filepath.Join(job, "host-key"), []byte(key)); err != nil {
				return err
			}
		}
		if p.Kind == "qemu" {
			if _, err := h.guestKey(ctx, p, job); err != nil {
				return fmt.Errorf("recover the guest public host key through the trusted console: %w", err)
			}
		}
		if err := savePhase("booted"); err != nil {
			return err
		}
	}
	if record.Phase == "booted" {
		if mode == "" {
			token, err := readInstallCredential(credential, p.VMID)
			if err != nil {
				return err
			}
			if err := h.provision(ctx, record, review.Digest, token, job, "running"); err != nil {
				return err
			}
		}
		hostKey, err := h.guestKey(ctx, p, job)
		if err != nil {
			return err
		}
		if err := h.events.Encode(installEvent{Ready: &installAccess{Plan: p, HostKey: hostKey}}); err != nil {
			return err
		}
		if err := h.expect("verified"); err != nil {
			return err
		}
		if err := savePhase("verified"); err != nil {
			return err
		}
	}
	if record.Phase != "verified" {
		return fmt.Errorf("operation is in phase %s; inspect %s", record.Phase, stateFile)
	}
	if err := clean(); err != nil {
		return err
	}
	if err := savePhase("complete"); err != nil {
		return err
	}
	return h.events.Encode(installEvent{Done: true})
}

func readInstallCredential(path string, id int) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	token := strings.TrimSuffix(string(raw), "\n")
	prefix := fmt.Sprintf("oikela-job-%d@pve!workload=", id)
	if !strings.HasPrefix(token, prefix) || len(token) == len(prefix) || strings.ContainsAny(token, " \t\r\n") {
		return "", fmt.Errorf("incomplete or invalid job credential; reconcile enrollment on the provider host")
	}
	return token, nil
}

func (h hostInstaller) expect(want string) error {
	got, err := h.input.ReadString('\n')
	if err != nil || strings.TrimSpace(got) != want {
		if want == "verified" {
			return fmt.Errorf("installer did not receive workstation access confirmation")
		}
		return fmt.Errorf("installer did not receive approval confirmation")
	}
	return nil
}

func (h hostInstaller) prepare(ctx context.Context, site installSite) (proxmox.WorkloadPlan, error) {
	p := site.Target
	address, err := h.allocate(ctx, site, "", p.VMID)
	if err != nil {
		return p, err
	}
	p.Address = address
	p.Boot = true
	p.Nesting = p.Kind == "lxc"
	out, err := h.command(ctx, "python3", filepath.Join(h.helpers, "workload-image.py"), "--resolve", p.Kind)
	if err != nil {
		return p, err
	}
	var image struct {
		URL      string `json:"image_url"`
		Checksum string `json:"image_checksum"`
	}
	if err := json.Unmarshal(out, &image); err != nil {
		return p, err
	}
	p.ImageURL, p.ImageChecksum = image.URL, image.Checksum
	return p, nil
}

func (h hostInstaller) checkAllocation(ctx context.Context, site installSite, address string, id int) error {
	_, err := h.allocate(ctx, site, address, id)
	return err
}

var networkSetting = regexp.MustCompile(`(?:^|,)ip=([^,]+)`)

func (h hostInstaller) allocate(ctx context.Context, site installSite, selected string, id int) (string, error) {
	network, err := netip.ParsePrefix(site.Network)
	gateway, gwErr := netip.ParseAddr(site.Target.Gateway)
	if err != nil || gwErr != nil || !network.Addr().Is4() || network != network.Masked() ||
		network.Bits() < 16 || network.Bits() > 30 || !network.Contains(gateway) || site.Reserved == nil {
		return "", fmt.Errorf("provide an IPv4 subnet (/16 through /30), gateway and authoritative reserved_ipv4 list")
	}
	used := map[netip.Addr]bool{gateway: true}
	for _, value := range site.Reserved {
		ip, err := netip.ParseAddr(value)
		if err != nil || !ip.Is4() {
			return "", fmt.Errorf("invalid reserved IPv4 address %q", value)
		}
		used[ip] = true
	}
	records, err := filepath.Glob(filepath.Join(h.dir, "*", "state.json"))
	if err != nil {
		return "", err
	}
	for _, path := range records {
		var record installRecord
		if err := loadInstallJSON(path, &record); err != nil {
			return "", err
		}
		if record.Plan.VMID != id {
			if record.Site.Controller == site.Controller && record.Plan.Origin == site.Target.Origin &&
				(record.Plan.Operator != site.Target.Operator || record.Plan.PublicKey != site.Target.PublicKey) {
				return "", fmt.Errorf("operator identity differs from the saved installer profile in %s", path)
			}
			ip, err := netip.ParsePrefix(record.Plan.Address)
			if err != nil {
				return "", fmt.Errorf("invalid address in %s", path)
			}
			used[ip.Addr()] = true
		}
	}
	raw, err := h.command(ctx, "pvesh", "get", "/cluster/resources", "--type", "vm", "--output-format", "json")
	if err != nil {
		return "", err
	}
	var guests []struct {
		VMID       int
		Node, Type string
	}
	if err := json.Unmarshal(raw, &guests); err != nil || guests == nil {
		return "", fmt.Errorf("invalid provider guest inventory")
	}
	for _, guest := range guests {
		if guest.VMID == id {
			return "", fmt.Errorf("guest ID %d already exists", id)
		}
		if guest.Type != "qemu" && guest.Type != "lxc" {
			return "", fmt.Errorf("unexpected provider guest type %q", guest.Type)
		}
		path := fmt.Sprintf("/nodes/%s/%s/%d/config", guest.Node, guest.Type, guest.VMID)
		raw, err := h.command(ctx, "pvesh", "get", path, "--output-format", "json")
		if err != nil {
			return "", err
		}
		var config map[string]json.RawMessage
		if err := json.Unmarshal(raw, &config); err != nil || config == nil {
			return "", fmt.Errorf("invalid guest network inventory for %d", guest.VMID)
		}
		for key, field := range config {
			if !strings.HasPrefix(key, "ipconfig") && !(guest.Type == "lxc" && strings.HasPrefix(key, "net")) {
				continue
			}
			var setting string
			if err := json.Unmarshal(field, &setting); err != nil {
				return "", err
			}
			if match := networkSetting.FindStringSubmatch(setting); match != nil && match[1] != "dhcp" && match[1] != "manual" {
				ip, err := netip.ParsePrefix(match[1])
				if err != nil {
					return "", fmt.Errorf("invalid static configuration on guest %d", guest.VMID)
				}
				used[ip.Addr()] = true
			}
		}
	}
	return selectInstallAddress(network, used, selected)
}

func selectInstallAddress(network netip.Prefix, used map[netip.Addr]bool, selected string) (string, error) {
	for ip := network.Addr().Next(); network.Contains(ip) && network.Contains(ip.Next()); ip = ip.Next() {
		address := netip.PrefixFrom(ip, network.Bits()).String()
		if !used[ip] && (selected == "" || address == selected) {
			return address, nil
		}
	}
	if selected != "" {
		return "", fmt.Errorf("approved static IP %s is no longer available", selected)
	}
	return "", fmt.Errorf("no available static IP in %s", network)
}
