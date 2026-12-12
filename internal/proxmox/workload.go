package proxmox

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// WorkloadPlan creates a new guest from a checksum-bound upstream artifact.
type WorkloadPlan struct {
	Origin        string `json:"origin"`
	Node          string `json:"node"`
	Kind          string `json:"kind"`
	ImageURL      string `json:"image_url"`
	ImageChecksum string `json:"image_checksum"`
	ImageStorage  string `json:"image_storage"`
	VMID          int    `json:"vmid"`
	Name          string `json:"name"`
	Storage       string `json:"storage"`
	Zone          string `json:"zone"`
	Bridge        string `json:"bridge"`
	Address       string `json:"address"`
	Gateway       string `json:"gateway"`
	Operator      string `json:"operator"`
	PublicKey     string `json:"public_key"`
	Boot          bool   `json:"boot"`
	Nesting       bool   `json:"nesting,omitempty"`
	ManagementKey string `json:"management_key,omitempty"`
	OperationID   string `json:"operation_id,omitempty"`
	Controller    bool   `json:"controller,omitempty"`
	AutoBoot      bool   `json:"auto_boot,omitempty"`
}

var vmImage = regexp.MustCompile(`^https://cdimage\.debian\.org/images/cloud/trixie/([0-9]{8}-[0-9]+)/debian-13-genericcloud-amd64-([0-9]{8}-[0-9]+)\.qcow2$`)
var ctImage = regexp.MustCompile(`^https://download\.proxmox\.com/images/system/debian-13-standard_13\.[0-9]+-[0-9]+_amd64\.tar\.zst$`)
var workloadOperator = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,30}$`)
var operationID = regexp.MustCompile(`^[a-f0-9]{24}$`)
var checksum = regexp.MustCompile(`^(?:[a-f0-9]{64}|[a-f0-9]{128})$`)

type Grant struct {
	Path       string   `json:"path"`
	Privileges []string `json:"privileges"`
}

type WorkloadReview struct {
	Plan        WorkloadPlan `json:"target"`
	Create      url.Values   `json:"create_form"`
	Grants      []Grant      `json:"grants"`
	ImageVolume string       `json:"image_volume"`
	Digest      string       `json:"approval_sha256"`
}

func usableIPv4(prefix netip.Prefix, addr netip.Addr) bool {
	if !prefix.Contains(addr) || !addr.Is4() {
		return false
	}
	octets := addr.As4()
	hostMask := uint32(1)<<(32-prefix.Bits()) - 1
	host := binary.BigEndian.Uint32(octets[:]) & hostMask
	return host != 0 && host != hostMask
}

func validEd25519(key string) bool {
	body, ok := strings.CutPrefix(key, "ssh-ed25519 ")
	raw, err := base64.StdEncoding.DecodeString(body)
	return ok && err == nil && len(raw) == 51 &&
		string(raw[:19]) == "\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20"
}

// NonRootOperator recognizes an account name supported by VM provisioning.
func NonRootOperator(name string) bool {
	return name != "root" && workloadOperator.MatchString(name)
}

// OperatorPublicKey normalizes a single Ed25519 public key with an optional comment.
func OperatorPublicKey(value string) (string, error) {
	value = strings.TrimSpace(value)
	fields := strings.Fields(value)
	if len(fields) < 2 || strings.ContainsAny(value, "\r\n") {
		return "", fmt.Errorf("enter one OpenSSH Ed25519 public key")
	}
	key := strings.Join(fields[:2], " ")
	if !validEd25519(key) {
		return "", fmt.Errorf("enter a valid OpenSSH Ed25519 public key")
	}
	return key, nil
}

func (p WorkloadPlan) sshKeys() string {
	if p.ManagementKey == "" {
		return p.PublicKey
	}
	return p.PublicKey + "\n" + p.ManagementKey
}

func (p WorkloadPlan) Review() (WorkloadReview, error) {
	u, err := url.Parse(p.Origin)
	ip, ipErr := netip.ParsePrefix(p.Address)
	gw, gwErr := netip.ParseAddr(p.Gateway)
	key := strings.Fields(p.PublicKey)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || p.Origin != "https://"+u.Host ||
		!label.MatchString(p.Node) || !label.MatchString(p.Name) || !label.MatchString(p.Storage) ||
		!label.MatchString(p.ImageStorage) || p.Storage == p.ImageStorage ||
		!label.MatchString(p.Zone) || !label.MatchString(p.Bridge) ||
		(p.Kind != "qemu" && p.Kind != "lxc") ||
		p.VMID < 100 || p.VMID > 999999999 || (p.OperationID == "" && (p.VMID < 9900 || p.VMID > 9999)) ||
		(p.Controller && (p.Kind != "qemu" || p.OperationID == "")) || !checksum.MatchString(p.ImageChecksum) ||
		ipErr != nil || gwErr != nil || !ip.Addr().Is4() || !gw.Is4() ||
		ip.Bits() < 8 || ip.Bits() > 30 || !ip.Contains(gw) || ip.Addr() == gw ||
		!usableIPv4(ip, ip.Addr()) || !usableIPv4(ip, gw) ||
		len(key) != 2 || key[0] != "ssh-ed25519" || strings.Join(key, " ") != p.PublicKey {
		return WorkloadReview{}, fmt.Errorf("invalid workload profile: specify verified image, reserved target, separate image and guest storage, IPv4 network and bare Ed25519 public key")
	}
	if !validEd25519(p.PublicKey) || (p.ManagementKey != "" && !validEd25519(p.ManagementKey)) ||
		(p.OperationID != "" && !operationID.MatchString(p.OperationID)) ||
		(p.Kind != "qemu" && (p.ManagementKey != "" || p.OperationID != "")) {
		return WorkloadReview{}, fmt.Errorf("invalid Ed25519 public key")
	}
	content := "import"
	if p.Kind == "qemu" {
		match := vmImage.FindStringSubmatch(p.ImageURL)
		if p.Nesting {
			return WorkloadReview{}, fmt.Errorf("nesting is an LXC-only setting")
		}
		if len(match) == 0 || match[1] != match[2] || len(p.ImageChecksum) != 128 || !NonRootOperator(p.Operator) {
			return WorkloadReview{}, fmt.Errorf("VM requires a dated Debian 13 genericcloud image, SHA-512 and non-root operator")
		}
	} else {
		if !ctImage.MatchString(p.ImageURL) || !workloadOperator.MatchString(p.Operator) {
			return WorkloadReview{}, fmt.Errorf("LXC requires a Proxmox Debian 13 archive and a valid operator")
		}
		content = "vztmpl"
	}
	id := strconv.Itoa(p.VMID)
	imageName := "oikela-" + id + "-" + p.ImageChecksum[:16] + "-" + path.Base(p.ImageURL)
	if p.OperationID != "" {
		imageName = p.OperationID + "-" + imageName
	}
	image := p.ImageStorage + ":" + content + "/" + imageName
	form := url.Values{"vmid": {id}, "cores": {"2"}, "memory": {"2048"}, "onboot": {"0"}, "start": {"0"}}
	if p.AutoBoot {
		if !p.Controller || p.Kind != "qemu" || !p.Boot {
			return WorkloadReview{}, fmt.Errorf("automatic initial boot is limited to the reviewed controller VM")
		}
		form.Set("onboot", "1")
	}
	privileges := []string{"VM.Allocate", "VM.Audit", "VM.Config.CPU", "VM.Config.Memory", "VM.Config.Network", "VM.Config.Options", "VM.Config.Disk"}
	if p.Kind == "qemu" {
		form.Set("name", p.Name)
		if p.OperationID != "" {
			form.Set("description", "Oikela operation "+p.OperationID)
		}
		form.Set("net0", "virtio,bridge="+p.Bridge+",firewall=1")
		form.Set("scsi0", p.Storage+":0,import-from="+image)
		form.Set("ide2", p.Storage+":cloudinit")
		form.Set("scsihw", "virtio-scsi-pci")
		form.Set("boot", "order=scsi0")
		form.Set("ostype", "l26")
		form.Set("serial0", "socket")
		form.Set("vga", "serial0")
		form.Set("citype", "nocloud")
		form.Set("ciuser", p.Operator)
		// Proxmox validates this field before URI-decoding it. Encode both
		// spaces and literal '+' in the key before the outer form encoding.
		form.Set("sshkeys", strings.ReplaceAll(url.QueryEscape(p.sshKeys()), "+", "%20"))
		form.Set("ipconfig0", "ip="+p.Address+",gw="+p.Gateway)
		form.Set("ciupgrade", "0")
		privileges = append(privileges, "VM.Config.Cloudinit", "VM.Config.HWType")
	} else {
		form.Set("hostname", p.Name)
		form.Set("ostemplate", image)
		form.Set("rootfs", p.Storage+":8")
		form.Set("unprivileged", "1")
		if p.Nesting {
			form.Set("features", "nesting=1")
		}
		form.Set("net0", "name=eth0,bridge="+p.Bridge+",firewall=1,ip="+p.Address+",gw="+p.Gateway+",type=veth")
		// Legacy rehearsal plans explicitly select root. The installer uses the
		// trusted local container console to configure its non-root operator.
		if p.Operator == "root" {
			form.Set("ssh-public-keys", p.PublicKey)
		}
	}
	if p.Boot {
		privileges = append(privileges, "VM.PowerMgmt")
	}
	review := WorkloadReview{
		Plan: p, Create: form, ImageVolume: image,
		Grants: []Grant{
			{"/vms/" + id, privileges},
			{"/storage/" + p.Storage, []string{"Datastore.AllocateSpace"}},
			{"/storage/" + p.ImageStorage, []string{"Datastore.Audit"}},
			{"/sdn/zones/" + p.Zone + "/" + p.Bridge, []string{"SDN.Use"}},
		},
	}
	b, err := json.Marshal(review)
	if err != nil {
		return WorkloadReview{}, err
	}
	review.Digest = sum256(b)
	return review, nil
}

func (r *Reader) ProvisionWorkload(ctx context.Context, p WorkloadPlan, approval string) (string, error) {
	review, err := p.Review()
	if err != nil {
		return "", err
	}
	if r.origin != p.Origin || approval != review.Digest {
		return "", fmt.Errorf("workload approval mismatch")
	}
	base := "/nodes/" + p.Node + "/" + p.Kind
	var task string
	if err := r.request(ctx, http.MethodPost, base, review.Create, &task); err != nil {
		return "", fmt.Errorf("creation unconfirmed; inspect target and provider tasks before retry: %w", err)
	}
	if err := r.waitWorkloadTask(ctx, p.Node, task); err != nil {
		return task, err
	}
	target := base + "/" + strconv.Itoa(p.VMID)
	if err := r.verifyStoppedWorkload(ctx, p, target); err != nil {
		return task, err
	}
	if !p.Boot {
		return task, nil
	}
	bootTask, err := r.startWorkload(ctx, p, target)
	if bootTask == "" {
		return task, err
	}
	return bootTask, err
}

// StartStoppedWorkload is a recovery action after reconciliation of prior tasks.
func (r *Reader) StartStoppedWorkload(ctx context.Context, p WorkloadPlan, approval string) (string, error) {
	if !p.Boot {
		return "", fmt.Errorf("approved plan does not permit boot")
	}
	if err := r.VerifyStoppedWorkload(ctx, p, approval); err != nil {
		return "", err
	}
	target := "/nodes/" + p.Node + "/" + p.Kind + "/" + strconv.Itoa(p.VMID)
	return r.startWorkload(ctx, p, target)
}

func (r *Reader) startWorkload(ctx context.Context, p WorkloadPlan, target string) (string, error) {
	var bootTask string
	if err := r.request(ctx, http.MethodPost, target+"/status/start", url.Values{}, &bootTask); err != nil {
		return "", fmt.Errorf("boot unconfirmed; inspect target before retry: %w", err)
	}
	if err := r.waitWorkloadTask(ctx, p.Node, bootTask); err != nil {
		return bootTask, err
	}
	var status struct{ Status string }
	if err := r.get(ctx, target+"/status/current", &status); err != nil {
		return bootTask, err
	}
	if status.Status != "running" {
		return bootTask, fmt.Errorf("guest is not running")
	}
	return bootTask, nil
}

// VerifyStoppedWorkload checks an existing guest without creating or starting it.
func (r *Reader) VerifyStoppedWorkload(ctx context.Context, p WorkloadPlan, approval string) error {
	review, err := p.Review()
	if err != nil {
		return err
	}
	if r.origin != p.Origin || approval != review.Digest {
		return fmt.Errorf("workload approval mismatch")
	}
	target := "/nodes/" + p.Node + "/" + p.Kind + "/" + strconv.Itoa(p.VMID)
	return r.verifyStoppedWorkload(ctx, p, target)
}

// VerifyRunningWorkload reconciles a possible boot without submitting a write.
func (r *Reader) VerifyRunningWorkload(ctx context.Context, p WorkloadPlan, approval string) error {
	review, err := p.Review()
	if err != nil {
		return err
	}
	if r.origin != p.Origin || approval != review.Digest || !p.Boot {
		return fmt.Errorf("workload approval mismatch")
	}
	target := "/nodes/" + p.Node + "/" + p.Kind + "/" + strconv.Itoa(p.VMID)
	return r.verifyWorkloadState(ctx, p, target, "running")
}

func (r *Reader) verifyStoppedWorkload(ctx context.Context, p WorkloadPlan, target string) error {
	return r.verifyWorkloadState(ctx, p, target, "stopped")
}

func (r *Reader) verifyWorkloadState(ctx context.Context, p WorkloadPlan, target, expected string) error {
	var config map[string]json.RawMessage
	if err := r.get(ctx, target+"/config", &config); err != nil {
		return err
	}
	if err := checkWorkloadNetwork(p, config); err != nil {
		return err
	}
	nameKey := "name"
	if p.Kind == "lxc" {
		nameKey = "hostname"
	}
	var name string
	if json.Unmarshal(config[nameKey], &name) != nil || name != p.Name {
		return fmt.Errorf("created guest name differs")
	}
	var status struct{ Status string }
	if err := r.get(ctx, target+"/status/current", &status); err != nil {
		return err
	}
	if err := checkWorkloadConfig(p, config); err != nil {
		return err
	}
	if err := checkWorkloadStorage(p, config); err != nil {
		return err
	}
	if status.Status != expected {
		return fmt.Errorf("expected %s guest", expected)
	}
	return nil
}

func checkWorkloadNetwork(p WorkloadPlan, config map[string]json.RawMessage) error {
	for key := range config {
		if (strings.HasPrefix(key, "net") && key != "net0") || (strings.HasPrefix(key, "ipconfig") && key != "ipconfig0") {
			return fmt.Errorf("unexpected additional network configuration")
		}
	}
	var net string
	if json.Unmarshal(config["net0"], &net) != nil || !strings.Contains(","+net+",", ",bridge="+p.Bridge+",") ||
		!strings.Contains(","+net+",", ",firewall=1,") {
		return fmt.Errorf("guest network differs from approved bridge or firewall flag")
	}
	var onboot statusFlag
	if json.Unmarshal(config["onboot"], &onboot) != nil || bool(onboot) != p.AutoBoot {
		return fmt.Errorf("guest automatic startup differs from the reviewed plan")
	}
	address := net
	if p.Kind == "qemu" {
		if json.Unmarshal(config["ipconfig0"], &address) != nil {
			return fmt.Errorf("missing cloud-init network")
		}
	}
	var ip, gateway string
	for _, setting := range strings.Split(address, ",") {
		key, value, _ := strings.Cut(setting, "=")
		switch key {
		case "ip":
			if ip != "" {
				return fmt.Errorf("duplicate guest address setting")
			}
			ip = value
		case "gw":
			if gateway != "" {
				return fmt.Errorf("duplicate guest gateway setting")
			}
			gateway = value
		case "ip6":
			if value == "dhcp" || value == "auto" {
				return fmt.Errorf("guest has dynamic IPv6 configuration")
			}
		}
	}
	if ip != p.Address || gateway != p.Gateway {
		return fmt.Errorf("guest network address differs from reviewed plan")
	}
	if p.Kind == "lxc" {
		var flag statusFlag
		if json.Unmarshal(config["unprivileged"], &flag) != nil || !bool(flag) {
			return fmt.Errorf("container must be unprivileged")
		}
	}
	return nil
}

func (r *Reader) waitWorkloadTask(ctx context.Context, node, task string) error {
	if !strings.HasPrefix(task, "UPID:"+node+":") {
		return fmt.Errorf("unexpected task ID")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		var state struct {
			Status     string
			ExitStatus string
		}
		if err := r.get(ctx, "/nodes/"+node+"/tasks/"+url.PathEscape(task)+"/status", &state); err != nil {
			return err
		}
		if state.Status == "stopped" && state.ExitStatus == "OK" {
			return nil
		}
		if state.Status != "running" {
			return fmt.Errorf("provider task did not complete successfully; inspect task before retry")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func checkWorkloadConfig(p WorkloadPlan, config map[string]json.RawMessage) error {
	var cores int
	if json.Unmarshal(config["cores"], &cores) != nil || cores != 2 {
		return fmt.Errorf("workload cores differs from plan")
	}
	// Proxmox QEMU reports this property as a string while LXC uses a number.
	if memory := string(config["memory"]); memory != "2048" && (p.Kind != "qemu" || memory != `"2048"`) {
		return fmt.Errorf("workload memory differs from plan")
	}
	if p.Kind == "lxc" && p.Nesting {
		var features string
		if json.Unmarshal(config["features"], &features) != nil || features != "nesting=1" {
			return fmt.Errorf("LXC features differ from plan: expected nesting=1")
		}
	}
	if p.Kind == "qemu" {
		if p.OperationID != "" {
			var description string
			if json.Unmarshal(config["description"], &description) != nil || strings.TrimSpace(description) != "Oikela operation "+p.OperationID {
				return fmt.Errorf("guest does not match the recorded Oikela operation")
			}
		}
		for key, expected := range map[string]string{"ciuser": p.Operator, "boot": "order=scsi0", "serial0": "socket", "citype": "nocloud"} {
			var actual string
			if json.Unmarshal(config[key], &actual) != nil || actual != expected {
				return fmt.Errorf("VM %s differs from plan", key)
			}
		}
		var encoded string
		if json.Unmarshal(config["sshkeys"], &encoded) != nil {
			return fmt.Errorf("missing VM SSH key")
		}
		actual, err := url.PathUnescape(encoded)
		actualKeys := strings.Split(strings.TrimSpace(actual), "\n")
		expectedKeys := strings.Split(p.sshKeys(), "\n")
		slices.Sort(actualKeys)
		slices.Sort(expectedKeys)
		if err != nil || !slices.Equal(actualKeys, expectedKeys) {
			return fmt.Errorf("VM SSH key differs from plan")
		}
	}
	return nil
}

func checkWorkloadStorage(p WorkloadPlan, config map[string]json.RawMessage) error {
	found := false
	cloudInit := false
	for key, raw := range config {
		isDisk := key == "rootfs" || rehearsalDevice.MatchString(key) && !strings.HasPrefix(key, "net")
		if !isDisk {
			if strings.HasPrefix(key, "mp") || strings.HasPrefix(key, "hostpci") || strings.HasPrefix(key, "virtiofs") {
				return fmt.Errorf("unexpected workload attachment %s", key)
			}
			continue
		}
		var volume string
		if json.Unmarshal(raw, &volume) != nil || !strings.HasPrefix(volume, p.Storage+":") {
			return fmt.Errorf("workload volume %s is outside approved storage", key)
		}
		switch {
		case p.Kind == "qemu" && key == "scsi0":
			found = true
		case p.Kind == "qemu" && key == "ide2" && strings.Contains(volume, "cloudinit") && strings.Contains(volume, "media=cdrom"):
			cloudInit = true
		case p.Kind == "lxc" && key == "rootfs":
			found = true
		default:
			return fmt.Errorf("unexpected workload disk %s", key)
		}
	}
	if !found || (p.Kind == "qemu" && !cloudInit) {
		return fmt.Errorf("workload has no provisioned disk")
	}
	return nil
}
