package proxmox

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

type EnrollmentTarget struct {
	Origin       string
	Node         string
	VMID         int
	Zone         string
	Bridge       string
	DiskStorage  string
	ImageStorage string
	ISOStorage   string `json:",omitempty"`
}

// EnrollmentPreferences carries verified site preferences into the controller.
type EnrollmentPreferences struct {
	EnrollmentTarget
	ProviderCA []byte          `json:",omitempty"`
	Network    *NetworkDetails `json:",omitempty"`
}

type NodeStorage struct {
	ID        string     `json:"storage"`
	Content   string     `json:"content"`
	Type      string     `json:"type"`
	Active    statusFlag `json:"active"`
	Enabled   statusFlag `json:"enabled"`
	Available int64      `json:"avail"`
}

func (s NodeStorage) Eligible(content string, bytes int64) bool {
	return bool(s.Active && s.Enabled) && s.Available >= bytes && slices.Contains(strings.Split(s.Content, ","), content)
}

func (s NodeStorage) ImageStaging(bytes int64) bool {
	return s.Eligible("import", bytes) && slices.Contains([]string{"dir", "nfs", "cifs", "cephfs"}, s.Type) &&
		!slices.ContainsFunc(strings.Split(s.Content, ","), func(kind string) bool { return kind != "import" && kind != "vztmpl" })
}

// EnrollmentOrigin accepts a Proxmox browser URL or a hostname. An
// unqualified hostname uses the native Proxmox HTTPS port.
func EnrollmentOrigin(input string) (string, error) {
	input = strings.TrimSpace(input)
	bare := !strings.Contains(input, "://")
	if bare {
		if addr, err := netip.ParseAddr(input); err == nil && addr.Is6() {
			input = "[" + input + "]"
		}
		input = "https://" + input
	}
	u, err := url.Parse(input)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" ||
		(u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("enter the Proxmox HTTPS address, for example pve.example:8006")
	}
	if bare && u.Port() == "" {
		u.Host = net.JoinHostPort(u.Hostname(), "8006")
	}
	return "https://" + u.Host, nil
}

// OpenEnrollmentSession uses the native PVE login endpoint. The temporary
// administrator session belongs to the onboarding request and is never saved.
func OpenEnrollmentSession(ctx context.Context, origin, username, password string) (*Reader, error) {
	return OpenEnrollmentSessionWithCA(ctx, origin, username, password, nil)
}

func OpenEnrollmentSessionWithCA(ctx context.Context, origin, username, password string, ca []byte) (*Reader, error) {
	r, err := newReader(origin, ca)
	if err != nil {
		return nil, err
	}
	var result struct {
		Ticket   string `json:"ticket"`
		CSRF     string `json:"CSRFPreventionToken"`
		Username string `json:"username"`
	}
	form := url.Values{"username": {username}, "password": {password}}
	if err := r.request(ctx, http.MethodPost, "/access/ticket", form, &result); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(result.Ticket, "PVE:") || strings.HasPrefix(result.Ticket, "PVE:!tfa!") || result.CSRF == "" ||
		strings.ContainsAny(result.Ticket+result.CSRF, "\r\n") {
		return nil, fmt.Errorf("provider did not establish an administrator session; use a temporary administrator API token if interactive authentication is required")
	}
	if result.Username == "" || strings.ContainsAny(result.Username, "\r\n") {
		return nil, fmt.Errorf("provider did not identify the administrator session")
	}
	r.ticket, r.csrf, r.username = result.Ticket, result.CSRF, result.Username
	return r, nil
}

func (p EnrollmentTarget) Validate() error {
	if !label.MatchString(p.Node) || !label.MatchString(p.Zone) || !label.MatchString(p.Bridge) ||
		!label.MatchString(p.DiskStorage) || (p.ISOStorage != "" && !label.MatchString(p.ISOStorage)) || p.VMID < 100 || p.VMID > 999999999 ||
		(p.ImageStorage != "" && (!label.MatchString(p.ImageStorage) || p.ImageStorage == p.DiskStorage)) {
		return fmt.Errorf("select a node, SDN zone and bridge, guest storage and a valid VM ID")
	}
	return nil
}

func (r *Reader) NodeStorage(ctx context.Context, node string) ([]NodeStorage, error) {
	var stores []NodeStorage
	if !label.MatchString(node) {
		return nil, fmt.Errorf("invalid node")
	}
	err := r.get(ctx, "/nodes/"+node+"/storage", &stores)
	return stores, err
}

func (p EnrollmentTarget) AuditGrants() []Grant {
	return []Grant{
		{"/nodes/" + p.Node, []string{"Sys.Audit"}},
		{"/vms", []string{"VM.Audit"}},
		{"/storage/" + p.DiskStorage, []string{"Datastore.Audit"}},
		{"/storage/" + p.ImageStorage, []string{"Datastore.Audit"}},
	}
}

func (p EnrollmentTarget) ManagementGrants() []Grant {
	return []Grant{
		{"/vms/" + strconv.Itoa(p.VMID), []string{"VM.Allocate", "VM.Audit", "VM.Config.CPU", "VM.Config.Memory", "VM.Config.Network", "VM.Config.Options", "VM.Config.Disk", "VM.Config.Cloudinit", "VM.Config.HWType", "VM.PowerMgmt", "VM.Console"}},
		{"/storage/" + p.DiskStorage, []string{"Datastore.AllocateSpace"}},
		{"/storage/" + p.ImageStorage, []string{"Datastore.Audit", "Datastore.AllocateTemplate"}},
		{"/sdn/zones/" + p.Zone + "/" + p.Bridge, []string{"SDN.Use"}},
	}
}

func (r *Reader) VerifyGrants(ctx context.Context, grants []Grant) error {
	var actual map[string]map[string]int
	if err := r.get(ctx, "/access/permissions", &actual); err != nil {
		return err
	}
	expected := make(map[string][]string)
	for _, grant := range grants {
		expected[grant.Path] = grant.Privileges
	}
	auditVMs := slices.Contains(expected["/vms"], "VM.Audit")
	for _, path := range slices.Sorted(maps.Keys(actual)) {
		privileges := actual[path]
		if len(privileges) == 0 {
			continue
		}
		want, exists := expected[path]
		if !exists {
			// Proxmox also reports effective privileges on VM paths defined by
			// ACLs or pools. A projection of the reviewed /vms audit grant is
			// already in scope. Other privileges and paths still fail closed.
			id, child := strings.CutPrefix(path, "/vms/")
			vmid, err := strconv.Atoi(id)
			flag, onlyAudit := privileges["VM.Audit"]
			if child && err == nil && vmid >= 100 && strconv.Itoa(vmid) == id &&
				auditVMs && len(privileges) == 1 && onlyAudit && (flag == 0 || flag == 1) {
				continue
			}
			return fmt.Errorf("unexpected effective privileges on %s", path)
		}
		if !slices.Equal(slices.Sorted(maps.Keys(privileges)), slices.Sorted(slices.Values(want))) {
			return fmt.Errorf("effective privileges on %s differ from the reviewed scope", path)
		}
		for _, propagated := range privileges {
			if propagated != 0 && !(propagated == 1 && path == "/vms") {
				return fmt.Errorf("unexpected inherited provider grant")
			}
		}
		if path == "/vms" && privileges["VM.Audit"] != 1 {
			return fmt.Errorf("inventory permission must include guest configurations")
		}
		delete(expected, path)
	}
	if len(expected) > 0 {
		return fmt.Errorf("provider identity lacks required grants on %s", strings.Join(slices.Sorted(maps.Keys(expected)), ", "))
	}
	return nil
}

func (r *Reader) VerifyEnrollmentAuthority(ctx context.Context, target EnrollmentTarget) error {
	checks := []Grant{
		{"/access", []string{"Sys.Modify"}},
		{"/access/realm/pve", []string{"Realm.AllocateUser"}},
		{"/access/groups", []string{"User.Modify"}},
	}
	paths := map[string]bool{}
	for _, grant := range append(target.AuditGrants(), target.ManagementGrants()...) {
		if !paths[grant.Path] {
			checks = append(checks, Grant{grant.Path, []string{"Permissions.Modify"}})
			paths[grant.Path] = true
		}
	}
	for _, check := range checks {
		var effective map[string]map[string]int
		if err := r.get(ctx, "/access/permissions?"+url.Values{"path": {check.Path}}.Encode(), &effective); err != nil {
			return err
		}
		for _, privilege := range check.Privileges {
			if _, ok := effective[check.Path][privilege]; !ok {
				return fmt.Errorf("administrator session lacks %s on %s", privilege, check.Path)
			}
		}
	}
	return nil
}

// CreateIdentity calls only native Proxmox APIs. journal runs after every
// confirmed change so partial enrollment can be reconciled without replay.
func (r *Reader) CreateIdentity(ctx context.Context, suffix string, grants []Grant, journal func(string) error) (string, error) {
	if !label.MatchString(suffix) || len(suffix) > 24 {
		return "", fmt.Errorf("invalid enrollment identity suffix")
	}
	user := "oikela-" + suffix + "@pve"
	token := user + "!controller"
	write := func(method, path string, form url.Values, result any, confirmation string) error {
		if err := r.request(ctx, method, path, form, result); err != nil {
			return fmt.Errorf("%s unconfirmed: %w", confirmation, err)
		}
		return journal(confirmation)
	}
	if err := write(http.MethodPost, "/access/users", url.Values{"userid": {user}}, nil, "created user "+user); err != nil {
		return "", err
	}
	for i, grant := range grants {
		role := "Oikela_" + strings.ReplaceAll(suffix, "-", "_") + "_" + strconv.Itoa(i)
		if err := write(http.MethodPost, "/access/roles", url.Values{"roleid": {role}, "privs": {strings.Join(grant.Privileges, " ")}}, nil, "created role "+role); err != nil {
			return "", err
		}
		propagate := "0"
		if grant.Path == "/vms" {
			propagate = "1"
		}
		form := url.Values{"path": {grant.Path}, "roles": {role}, "users": {user}, "propagate": {propagate}}
		if err := write(http.MethodPut, "/access/acl", form, nil, "assigned "+role+" to "+user+" on "+grant.Path); err != nil {
			return "", err
		}
	}
	var result struct {
		ID     string `json:"full-tokenid"`
		Secret string `json:"value"`
	}
	if err := write(http.MethodPost, "/access/users/"+url.PathEscape(user)+"/token/controller", url.Values{"privsep": {"1"}}, &result, "created token "+token); err != nil {
		return "", err
	}
	if result.ID != token || result.Secret == "" {
		return "", fmt.Errorf("provider returned an unexpected token identity")
	}
	for i, grant := range grants {
		role := "Oikela_" + strings.ReplaceAll(suffix, "-", "_") + "_" + strconv.Itoa(i)
		propagate := "0"
		if grant.Path == "/vms" {
			propagate = "1"
		}
		form := url.Values{"path": {grant.Path}, "roles": {role}, "tokens": {token}, "propagate": {propagate}}
		if err := write(http.MethodPut, "/access/acl", form, nil, "assigned "+role+" to "+token+" on "+grant.Path); err != nil {
			return "", err
		}
	}
	return token + "=" + result.Secret, nil
}

func (r *Reader) OnlineNodes(ctx context.Context) ([]string, error) {
	var inventory []struct{ Node, Status string }
	if err := r.get(ctx, "/nodes", &inventory); err != nil {
		return nil, err
	}
	var nodes []string
	for _, node := range inventory {
		if node.Status == "online" && label.MatchString(node.Node) {
			nodes = append(nodes, node.Node)
		}
	}
	slices.Sort(nodes)
	return nodes, nil
}

func (r *Reader) NetworkBridges(ctx context.Context, node string) ([]string, error) {
	if !label.MatchString(node) {
		return nil, fmt.Errorf("invalid node")
	}
	var inventory []struct {
		Iface, Type string
		Active      statusFlag
	}
	if err := r.get(ctx, "/nodes/"+node+"/network", &inventory); err != nil {
		return nil, err
	}
	var bridges []string
	for _, network := range inventory {
		if (network.Type == "bridge" || network.Type == "OVSBridge" || network.Type == "vnet") &&
			bool(network.Active) && label.MatchString(network.Iface) {
			bridges = append(bridges, network.Iface)
		}
	}
	slices.Sort(bridges)
	return slices.Compact(bridges), nil
}

type GuestNetwork struct {
	Bridge string `json:"vnet"`
	Zone   string `json:"zone"`
}

func (r *Reader) GuestNetworks(ctx context.Context, node string) ([]GuestNetwork, error) {
	bridges, err := r.NetworkBridges(ctx, node)
	if err != nil {
		return nil, err
	}
	var virtual []GuestNetwork
	if err := r.get(ctx, "/cluster/sdn/vnets?running=1", &virtual); err != nil {
		return nil, err
	}
	var result []GuestNetwork
	for _, bridge := range bridges {
		zone := "localnetwork"
		for _, network := range virtual {
			if network.Bridge == bridge && label.MatchString(network.Zone) {
				zone = network.Zone
				break
			}
		}
		result = append(result, GuestNetwork{Bridge: bridge, Zone: zone})
	}
	// Active SDN VNets need not appear as ordinary host bridges.
	for _, network := range virtual {
		if label.MatchString(network.Bridge) && label.MatchString(network.Zone) && !slices.Contains(bridges, network.Bridge) {
			result = append(result, network)
		}
	}
	return result, nil
}

// NetworkDetails are discovery hints. Even a Proxmox DHCP range does not
// establish that Proxmox controls external DHCP or static reservations.
type NetworkDetails struct {
	// Only a live local bridge reports the host's own interface address.
	// SDN subnet prefixes do not identify a host.
	BridgeAddress string `json:"-"`
	CIDR, Gateway string
	DHCPRanges    []string
}

func (r *Reader) NetworkDefaults(ctx context.Context, node string, target GuestNetwork) (string, string) {
	details := r.DiscoverNetwork(ctx, node, target)
	return details.CIDR, details.Gateway
}

func (r *Reader) DiscoverNetwork(ctx context.Context, node string, target GuestNetwork) NetworkDetails {
	if !label.MatchString(node) || !label.MatchString(target.Bridge) {
		return NetworkDetails{}
	}
	var configured []struct {
		Iface, CIDR, Gateway string
		DHCPRanges           []string `json:"dhcp-range"`
	}
	path := "/cluster/sdn/vnets/" + target.Bridge + "/subnets?running=1"
	if target.Zone == "localnetwork" {
		path = "/nodes/" + node + "/network"
	}
	if r.get(ctx, path, &configured) != nil {
		return NetworkDetails{}
	}
	var result NetworkDetails
	for _, entry := range configured {
		if target.Zone == "localnetwork" && entry.Iface != target.Bridge {
			continue
		}
		subnet, err := netip.ParsePrefix(entry.CIDR)
		if err != nil || !subnet.Addr().Is4() {
			continue
		}
		if result.CIDR != "" {
			return NetworkDetails{}
		}
		result.CIDR = subnet.Masked().String()
		if target.Zone == "localnetwork" && usableIPv4(subnet, subnet.Addr()) {
			result.BridgeAddress = subnet.Addr().String()
		}
		if router, err := netip.ParseAddr(entry.Gateway); err == nil && usableIPv4(subnet, router) {
			result.Gateway = router.String()
		}
		for _, value := range entry.DHCPRanges {
			properties := make(map[string]string)
			for _, field := range strings.Split(value, ",") {
				name, address, ok := strings.Cut(strings.TrimSpace(field), "=")
				if ok {
					properties[name] = address
				}
			}
			start, end, ok := ipv4ExclusionRange(properties["start-address"] + "-" + properties["end-address"])
			if !ok || !subnet.Contains(start) || !subnet.Contains(end) {
				return NetworkDetails{} // Do not silently ignore an unrecognized DHCP exclusion.
			}
			result.DHCPRanges = append(result.DHCPRanges, start.String()+"-"+end.String())
		}
	}
	return result
}

func ipv4ExclusionRange(value string) (start, end netip.Addr, valid bool) {
	first, last, found := strings.Cut(value, "-")
	start, startErr := netip.ParseAddr(first)
	end, endErr := netip.ParseAddr(last)
	return start, end, found && startErr == nil && endErr == nil && start.Is4() && end.Is4() && start.Compare(end) <= 0
}

func (r *Reader) NextVMID(ctx context.Context) (int, error) {
	var raw json.RawMessage
	if err := r.get(ctx, "/cluster/nextid", &raw); err != nil {
		return 0, err
	}
	id, err := strconv.Atoi(strings.Trim(string(raw), `"`))
	if err != nil || id < 100 || id > 999999999 {
		return 0, fmt.Errorf("Proxmox returned an invalid VM ID")
	}
	return id, nil
}

func (r *Reader) CheckVacantVM(ctx context.Context, id int) error {
	if id < 100 || id > 999999999 {
		return fmt.Errorf("invalid disposable VM ID")
	}
	var available json.RawMessage
	if err := r.get(ctx, "/cluster/nextid?vmid="+strconv.Itoa(id), &available); err != nil {
		return err
	}
	if strings.Trim(string(available), `"`) != strconv.Itoa(id) {
		return fmt.Errorf("the reviewed VM ID is unavailable")
	}
	return nil
}

func (r *Reader) VMAllocations(ctx context.Context, vmid int) (map[netip.Addr]bool, error) {
	var guests []struct {
		ID   int `json:"vmid"`
		Node string
		Type string
	}
	if err := r.get(ctx, "/cluster/resources?type=vm", &guests); err != nil {
		return nil, err
	}
	used := make(map[netip.Addr]bool)
	for _, guest := range guests {
		if guest.ID == vmid {
			return nil, fmt.Errorf("VM ID %d is already in use", vmid)
		}
		if !label.MatchString(guest.Node) || (guest.Type != "qemu" && guest.Type != "lxc") || guest.ID < 100 {
			return nil, fmt.Errorf("unexpected provider inventory")
		}
		var config map[string]any
		path := fmt.Sprintf("/nodes/%s/%s/%d/config", guest.Node, guest.Type, guest.ID)
		if err := r.get(ctx, path, &config); err != nil {
			return nil, err
		}
		for key, raw := range config {
			if !strings.HasPrefix(key, "ipconfig") && !(guest.Type == "lxc" && strings.HasPrefix(key, "net")) {
				continue
			}
			value, ok := raw.(string)
			if !ok {
				return nil, fmt.Errorf("unexpected guest network configuration")
			}
			for _, field := range strings.Split(value, ",") {
				address, ok := strings.CutPrefix(field, "ip=")
				if !ok || address == "dhcp" || address == "manual" {
					continue
				}
				claimed, err := netip.ParsePrefix(address)
				if err != nil {
					return nil, fmt.Errorf("cannot verify address allocation for guest %d", guest.ID)
				}
				used[claimed.Addr()] = true
			}
		}
	}
	return used, nil
}

func (r *Reader) CheckVMAllocation(ctx context.Context, p WorkloadPlan) error {
	used, err := r.VMAllocations(ctx, p.VMID)
	if err != nil {
		return err
	}
	approved, err := netip.ParsePrefix(p.Address)
	if err != nil {
		return err
	}
	if used[approved.Addr()] {
		return fmt.Errorf("the requested address is already used by a provider guest")
	}
	return nil
}

func SelectStaticIPv4(network, gateway, requested, reservations string, used map[netip.Addr]bool) (string, error) {
	subnet, err := netip.ParsePrefix(network)
	router, routerErr := netip.ParseAddr(gateway)
	if err != nil || routerErr != nil || !subnet.Addr().Is4() || subnet != subnet.Masked() ||
		subnet.Bits() < 16 || subnet.Bits() > 30 || !usableIPv4(subnet, router) {
		return "", fmt.Errorf("supply an IPv4 subnet (/16–/30) and a usable gateway within it")
	}
	var excluded []netip.Prefix
	var ranges [][2]netip.Addr
	for _, value := range strings.FieldsFunc(reservations, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' }) {
		if address, err := netip.ParseAddr(value); err == nil && address.Is4() {
			excluded = append(excluded, netip.PrefixFrom(address, 32))
			continue
		}
		if start, end, valid := ipv4ExclusionRange(value); valid {
			ranges = append(ranges, [2]netip.Addr{start, end})
			continue
		}
		block, err := netip.ParsePrefix(value)
		if err != nil || !block.Addr().Is4() {
			return "", fmt.Errorf("reservations must be IPv4 addresses, ranges or CIDR blocks")
		}
		excluded = append(excluded, block)
	}
	available := func(address netip.Addr) bool {
		return usableIPv4(subnet, address) && address != router && !used[address] &&
			!slices.ContainsFunc(excluded, func(block netip.Prefix) bool { return block.Contains(address) }) &&
			!slices.ContainsFunc(ranges, func(block [2]netip.Addr) bool {
				return address.Compare(block[0]) >= 0 && address.Compare(block[1]) <= 0
			})
	}
	if requested != "" {
		ip, err := netip.ParseAddr(requested)
		if err != nil || !available(ip) {
			return "", fmt.Errorf("the requested static address is unavailable in this subnet")
		}
		return netip.PrefixFrom(ip, subnet.Bits()).String(), nil
	}
	for ip := subnet.Addr().Next(); subnet.Contains(ip.Next()); ip = ip.Next() {
		if available(ip) {
			return netip.PrefixFrom(ip, subnet.Bits()).String(), nil
		}
	}
	return "", fmt.Errorf("no available address in the selected subnet")
}
