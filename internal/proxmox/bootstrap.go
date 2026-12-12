// Package proxmox implements the first oikela infrastructure provider.
package proxmox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const gib = 1 << 30
const defaultControllerName = "oikela-controller"

var (
	label           = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	user            = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,30}$`)
	revision        = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	sha512Hex       = regexp.MustCompile(`^[0-9a-f]{128}$`)
	keyLine         = regexp.MustCompile(`^(ssh-|ecdsa-|sk-)[^[:space:]]+ [A-Za-z0-9+/]+={0,2}( [^\r\n]*)?$`)
	privateNetworks = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16")}
)

type Inventory struct {
	Schema         int              `json:"schema"`
	Profile        string           `json:"profile"`
	ControllerName *string          `json:"controller_name,omitempty"`
	Node           string           `json:"node"`
	Bridge         string           `json:"existing_guest_network"`
	Network        string           `json:"guest_network"`
	Gateway        string           `json:"guest_gateway"`
	Reserved       []string         `json:"reserved_networks"`
	Storage        string           `json:"guest_storage"`
	ImageSHA512    string           `json:"seed_image_sha512"`
	Operator       string           `json:"operator"`
	KeyRef         string           `json:"operator_key_ref"`
	RecoveryRef    string           `json:"recovery_ref"`
	Guests         map[string]Guest `json:"guests"`
}

func (i Inventory) controllerName() string {
	if i.ControllerName == nil {
		return defaultControllerName
	}
	return *i.ControllerName
}

type Guest struct {
	ID     int    `json:"id"`
	Kind   string `json:"kind"`
	IP     string `json:"ip"`
	Cores  int    `json:"cores"`
	Memory int    `json:"memory_mib"`
	Disk   int64  `json:"disk_gib"`
}

type Snapshot struct {
	Schema    int                `json:"schema"`
	Node      string             `json:"node"`
	Online    bool               `json:"online"`
	Memory    int                `json:"available_memory_mib"`
	IDs       []int              `json:"cluster_guest_ids"`
	Addresses []string           `json:"allocated_ipv4"`
	Networks  []string           `json:"allocated_ipv4_networks"`
	Storage   map[string]Storage `json:"storage"`
}

type Storage struct {
	Available bool     `json:"available"`
	Content   []string `json:"content"`
	GiB       int64    `json:"available_gib"`
}

type Plan struct {
	Revision  string     `json:"revision"`
	Release   string     `json:"release_sha256"`
	Inventory string     `json:"inventory_sha256"`
	Snapshot  string     `json:"snapshot_sha256"`
	Key       string     `json:"public_key_sha256"`
	Node      string     `json:"node"`
	ID        int        `json:"vmid"`
	Disk      int64      `json:"disk_gib"`
	Image     string     `json:"seed_image_sha512"`
	Commands  [][]string `json:"commands"`
	Resize    []string   `json:"resize_if_smaller"`
	Approval  string     `json:"approval_sha256,omitempty"`
}

type Runner func(context.Context, []string, []byte) ([]byte, error)

func Run(ctx context.Context, argv []string, input []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", argv[0], argv[1], err)
	}
	return out, nil
}

func decode[T any](input []byte) (T, error) {
	var result T
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return result, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return result, fmt.Errorf("expected exactly one JSON value")
	}
	return result, nil
}

func parseNetwork(value string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(value)
	if err != nil || !p.Addr().Is4() || p != p.Masked() {
		return netip.Prefix{}, fmt.Errorf("invalid IPv4 network %q", value)
	}
	return p, nil
}

func preflight(i Inventory, s Snapshot) (netip.Prefix, error) {
	var none netip.Prefix
	if i.Schema != 1 || i.Profile != "proxmox-controller" || len(i.Guests) != 1 {
		return none, fmt.Errorf("expected schema 1 controller-only inventory")
	}
	if !label.MatchString(i.controllerName()) {
		return none, fmt.Errorf("invalid controller_name: expected a lowercase DNS label")
	}
	for _, v := range []string{i.Node, i.Bridge, i.Storage, i.KeyRef, i.RecoveryRef} {
		if !label.MatchString(v) {
			return none, fmt.Errorf("invalid inventory identifier %q", v)
		}
	}
	if !user.MatchString(i.Operator) || i.Operator == "root" || !sha512Hex.MatchString(i.ImageSHA512) {
		return none, fmt.Errorf("invalid non-root operator or seed SHA-512")
	}
	g := i.Guests["controller"]
	if g.Kind != "vm" || g.ID < 100 || g.ID > 999999999 || g.Cores < 1 || g.Memory < 1 || g.Disk < 1 || g.Disk > (1<<33)-1 {
		return none, fmt.Errorf("invalid controller VM settings")
	}
	network, err := parseNetwork(i.Network)
	if err != nil {
		return none, err
	}
	if network.Bits() > 29 || !slices.ContainsFunc(privateNetworks, func(p netip.Prefix) bool {
		return p.Bits() <= network.Bits() && p.Contains(network.Addr())
	}) {
		return none, fmt.Errorf("controller network must be private and fit the gateway and guest")
	}
	gateway, gatewayErr := netip.ParseAddr(i.Gateway)
	ip, ipErr := netip.ParseAddr(g.IP)
	usable := func(addr netip.Addr) bool {
		if !network.Contains(addr) || addr == network.Addr() {
			return false
		}
		return network.Contains(addr.Next())
	}
	if gatewayErr != nil || ipErr != nil || !usable(gateway) || !usable(ip) || gateway == ip {
		return none, fmt.Errorf("invalid controller or gateway IP")
	}
	if i.Reserved == nil || s.Schema != 1 || s.Node != i.Node || !s.Online || s.IDs == nil || s.Addresses == nil || s.Networks == nil {
		return none, fmt.Errorf("incomplete snapshot or offline/wrong target node")
	}
	for _, id := range s.IDs {
		if id < 100 || id > 999999999 {
			return none, fmt.Errorf("invalid guest ID in snapshot")
		}
	}
	for _, value := range s.Addresses {
		if addr, err := netip.ParseAddr(value); err != nil || !addr.Is4() {
			return none, fmt.Errorf("invalid IPv4 allocation in snapshot")
		}
	}
	if slices.Contains(s.IDs, g.ID) || slices.Contains(s.Addresses, g.IP) {
		return none, fmt.Errorf("controller ID or address is already allocated")
	}
	if !slices.Contains(s.Networks, i.Network) || !slices.Contains(s.Addresses, i.Gateway) {
		return none, fmt.Errorf("existing bridge needs exact subnet and gateway in snapshot")
	}
	for _, value := range append(slices.Clone(i.Reserved), s.Networks...) {
		p, err := parseNetwork(value)
		if err != nil {
			return none, err
		}
		if p.Overlaps(network) && (p != network || slices.Contains(i.Reserved, value)) {
			return none, fmt.Errorf("controller network overlaps %s", p)
		}
	}
	store := s.Storage[i.Storage]
	if s.Memory < g.Memory || !store.Available || store.GiB < g.Disk || !slices.Contains(store.Content, "images") {
		return none, fmt.Errorf("controller memory or VM datastore capacity is unavailable")
	}
	return network, nil
}

func sum256(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func Review(ctx context.Context, inventory, snapshot, key []byte, rev, release string, run Runner) (Plan, error) {
	var plan Plan
	if !revision.MatchString(rev) || len(release) != 64 || strings.ToLower(release) != release {
		return plan, fmt.Errorf("invalid revision or release digest")
	}
	if _, err := hex.DecodeString(release); err != nil {
		return plan, fmt.Errorf("invalid release digest")
	}
	i, err := decode[Inventory](inventory)
	if err != nil {
		return plan, fmt.Errorf("inventory: %w", err)
	}
	s, err := decode[Snapshot](snapshot)
	if err != nil {
		return plan, fmt.Errorf("snapshot: %w", err)
	}
	network, err := preflight(i, s)
	if err != nil {
		return plan, err
	}
	if !keyLine.Match(bytes.TrimSuffix(key, []byte("\n"))) {
		return plan, fmt.Errorf("supply one bare OpenSSH public key")
	}
	if _, err := run(ctx, []string{"ssh-keygen", "-l", "-f", "/dev/stdin"}, key); err != nil {
		return plan, fmt.Errorf("public key verification: %w", err)
	}
	g := i.Guests["controller"]
	id := strconv.Itoa(g.ID)
	plan = Plan{
		Revision: rev, Release: release, Inventory: sum256(inventory), Snapshot: sum256(snapshot),
		Key: sum256(key), Node: i.Node, ID: g.ID, Disk: g.Disk, Image: i.ImageSHA512,
		Commands: [][]string{
			{"qm", "create", id, "--name", i.controllerName(), "--ostype", "l26", "--onboot", "0", "--scsihw", "virtio-scsi-pci", "--serial0", "socket", "--vga", "serial0"},
			{"qm", "set", id, "--scsi0", i.Storage + ":0,import-from=<image>"},
			{"qm", "set", id, "--ide2", i.Storage + ":cloudinit", "--boot", "order=scsi0", "--citype", "nocloud"},
			{"qm", "set", id, "--cores", strconv.Itoa(g.Cores), "--memory", strconv.Itoa(g.Memory),
				"--balloon", "0", "--onboot", "0", "--ciuser", i.Operator, "--sshkeys", "<key>", "--ciupgrade", "0",
				"--net0", "virtio,bridge=" + i.Bridge + ",firewall=1",
				"--ipconfig0", fmt.Sprintf("ip=%s/%d,gw=%s", g.IP, network.Bits(), i.Gateway)},
		},
		Resize: []string{"qm", "disk", "resize", id, "scsi0", fmt.Sprintf("%dG", g.Disk)},
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return Plan{}, err
	}
	plan.Approval = sum256(data)
	return plan, nil
}

func Apply(ctx context.Context, plan Plan, approval, node, imagePath string, key []byte, run Runner) error {
	if approval == "" || approval != plan.Approval || sum256(key) != plan.Key {
		return fmt.Errorf("approval or operator key does not match the reviewed plan")
	}
	if node != plan.Node {
		return fmt.Errorf("run apply only on the reviewed Proxmox node %s", plan.Node)
	}
	dir, err := os.MkdirTemp("", "oikela-controller-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	image := filepath.Join(dir, "seed.qcow2")
	if strings.ContainsAny(image, ",\r\n") {
		return fmt.Errorf("staging path cannot contain commas or newlines")
	}
	if err := stage(imagePath, image, plan.Image); err != nil {
		return err
	}
	out, err := run(ctx, []string{"qemu-img", "info", "-f", "qcow2", "--output=json", image}, nil)
	if err != nil {
		return err
	}
	var metadata struct {
		Format   string `json:"format"`
		Size     int64  `json:"virtual-size"`
		Backing  string `json:"backing-filename"`
		Specific struct {
			Data struct {
				DataFile string `json:"data-file"`
			} `json:"data"`
		} `json:"format-specific"`
	}
	if err := json.Unmarshal(out, &metadata); err != nil || metadata.Format != "qcow2" ||
		metadata.Backing != "" || metadata.Specific.Data.DataFile != "" || metadata.Size <= 0 || metadata.Size > plan.Disk*gib {
		return fmt.Errorf("seed must be a standalone QCOW2 that fits the reviewed root disk")
	}
	public := filepath.Join(dir, "operator.pub")
	if err := os.WriteFile(public, key, 0600); err != nil {
		return err
	}
	id := strconv.Itoa(plan.ID)
	if _, err := run(ctx, []string{"pvesh", "get", "/cluster/nextid", "--vmid", id}, nil); err != nil {
		return fmt.Errorf("live ID check failed: %w", err)
	}
	commands := slices.Clone(plan.Commands)
	if metadata.Size < plan.Disk*gib {
		commands = append(commands, plan.Resize)
	}
	for _, command := range commands {
		argv := slices.Clone(command)
		for n, arg := range argv {
			argv[n] = strings.NewReplacer("<image>", image, "<key>", public).Replace(arg)
		}
		if _, err := run(ctx, argv, nil); err != nil {
			return fmt.Errorf("apply stopped; inspect VM %s and task history before retrying: %w", id, err)
		}
	}
	out, err = run(ctx, []string{"qm", "status", id}, nil)
	if err != nil || strings.TrimSpace(string(out)) != "status: stopped" {
		return fmt.Errorf("cannot verify VM %s is stopped; inspect task history before retrying", id)
	}
	return nil
}

func stage(source, target, expected string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	hash := sha512.New()
	_, copyErr := io.Copy(io.MultiWriter(out, hash), in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return fmt.Errorf("seed SHA-512 does not match the reviewed image")
	}
	return nil
}
