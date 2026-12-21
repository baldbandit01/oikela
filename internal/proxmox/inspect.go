package proxmox

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Claims struct {
	Addresses []string `json:"allocated_ipv4"`
	Networks  []string `json:"allocated_ipv4_networks"`
	Memory    int      `json:"reserved_memory_mib"`
	Disk      int64    `json:"reserved_disk_gib"`
}

type Reader struct {
	origin   string
	token    string
	client   *http.Client
	ticket   string
	csrf     string
	username string
}

// PublicProviderCA keeps only the certificate blocks accepted by
// x509.CertPool.AppendCertsFromPEM. A file can also contain notes or keys.
// Only an absent bundle allows the system trust store.
func PublicProviderCA(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var public []byte
	for len(data) > 0 {
		block, rest := pem.Decode(data)
		if block == nil {
			break
		}
		data = rest
		if block.Type != "CERTIFICATE" || len(block.Headers) != 0 {
			continue
		}
		if _, err := x509.ParseCertificate(block.Bytes); err != nil {
			continue
		}
		public = append(public, pem.EncodeToMemory(block)...)
	}
	if len(public) == 0 {
		return nil, fmt.Errorf("CA file contains no valid certificate")
	}
	return public, nil
}

func NewReader(origin, token string, ca []byte) (*Reader, error) {
	if !strings.Contains(token, "!") || !strings.Contains(token, "=") ||
		strings.ContainsAny(token, "\r\n\t ") {
		return nil, fmt.Errorf("invalid Proxmox API token format")
	}
	r, err := newReader(origin, ca)
	if err != nil {
		return nil, err
	}
	r.token = token
	return r, nil
}

func newReader(origin string, ca []byte) (*Reader, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("provide a bare HTTPS Proxmox origin")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if len(ca) != 0 {
		roots, err := x509.SystemCertPool()
		if err != nil {
			return nil, fmt.Errorf("load system trust: %w", err)
		}
		if !roots.AppendCertsFromPEM(ca) {
			return nil, fmt.Errorf("CA file contains no valid certificate")
		}
		tlsConfig.RootCAs = roots
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = tlsConfig
	client := &http.Client{
		Transport: transport, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Reader{origin: "https://" + u.Host, client: client}, nil
}

func (r *Reader) authorize(req *http.Request) {
	if r.ticket != "" {
		req.AddCookie(&http.Cookie{Name: "PVEAuthCookie", Value: r.ticket})
		if req.Method != http.MethodGet {
			req.Header.Set("CSRFPreventionToken", r.csrf)
		}
	} else if r.token != "" {
		req.Header.Set("Authorization", "PVEAPIToken="+r.token)
	}
}

func (r *Reader) get(ctx context.Context, path string, dst any) error {
	return r.request(ctx, http.MethodGet, path, nil, dst)
}

func (r *Reader) request(ctx context.Context, method, path string, form url.Values, dst any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, r.origin+"/api2/json"+path, body)
	if err != nil {
		return fmt.Errorf("construct Proxmox %s %s", method, path)
	}
	r.authorize(req)
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := r.client.Do(req)
	if err != nil {
		return fmt.Errorf("Proxmox %s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if res.StatusCode == http.StatusBadRequest && len(form) > 0 {
			var envelope struct {
				Errors map[string]json.RawMessage `json:"errors"`
			}
			if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&envelope) == nil {
				var rejected []string
				for field := range form {
					if _, exists := envelope.Errors[field]; exists {
						rejected = append(rejected, field)
					}
				}
				slices.Sort(rejected)
				if len(rejected) > 0 {
					return fmt.Errorf("Proxmox %s %s returned HTTP %d; rejected fields: %s", method, path, res.StatusCode, strings.Join(rejected, ", "))
				}
			}
		}
		return fmt.Errorf("Proxmox %s %s returned HTTP %d", method, path, res.StatusCode)
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&envelope); err != nil ||
		len(envelope.Data) == 0 || (dst != nil && (string(envelope.Data) == "null" || json.Unmarshal(envelope.Data, dst) != nil)) {
		return fmt.Errorf("malformed Proxmox response for %s", path)
	}
	return nil
}

func (r *Reader) Inspect(ctx context.Context, node string, claimsData []byte) (Snapshot, error) {
	claims, err := decode[Claims](claimsData)
	if err != nil {
		return Snapshot{}, fmt.Errorf("operator claims: %w", err)
	}
	if !label.MatchString(node) || claims.Memory < 0 || claims.Disk < 0 || claims.Addresses == nil || claims.Networks == nil {
		return Snapshot{}, fmt.Errorf("invalid node or operator claims")
	}
	s := Snapshot{Schema: 1, Node: node, IDs: []int{}, Addresses: claims.Addresses, Networks: claims.Networks, Storage: map[string]Storage{}}
	for _, value := range s.Addresses {
		ip, err := netip.ParseAddr(value)
		if err != nil || !ip.Is4() {
			return Snapshot{}, fmt.Errorf("invalid IPv4 allocation in claims")
		}
	}
	for _, value := range s.Networks {
		if _, err := parseNetwork(value); err != nil {
			return Snapshot{}, err
		}
	}
	var nodes []struct {
		Node   string
		Status string
	}
	if err := r.get(ctx, "/nodes", &nodes); err != nil {
		return Snapshot{}, err
	}
	found := false
	for _, current := range nodes {
		if current.Node == node {
			if found || (current.Status != "online" && current.Status != "offline" && current.Status != "unknown") {
				return Snapshot{}, fmt.Errorf("unexpected target node status")
			}
			found = true
			s.Online = current.Status == "online"
		}
	}
	if !found {
		return Snapshot{}, fmt.Errorf("target node not visible")
	}
	var guests []struct {
		ID   int    `json:"vmid"`
		Kind string `json:"type"`
	}
	if err := r.get(ctx, "/cluster/resources?type=vm", &guests); err != nil {
		return Snapshot{}, err
	}
	for _, guest := range guests {
		if guest.ID < 100 || guest.ID > 999999999 || (guest.Kind != "qemu" && guest.Kind != "lxc") {
			return Snapshot{}, fmt.Errorf("invalid Proxmox guest listing")
		}
		s.IDs = append(s.IDs, guest.ID)
	}
	slices.Sort(s.IDs)
	s.IDs = slices.Compact(s.IDs)
	if s.Online {
		if err := r.inspectOnline(ctx, &s, claims); err != nil {
			return Snapshot{}, err
		}
	}
	slices.Sort(s.Addresses)
	s.Addresses = slices.Compact(s.Addresses)
	slices.Sort(s.Networks)
	s.Networks = slices.Compact(s.Networks)
	return s, nil
}

// Proxmox exposes status flags as either booleans or numeric 0/1.
type statusFlag bool

func (f *statusFlag) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true", "1":
		*f = true
	case "false", "0":
		*f = false
	default:
		return fmt.Errorf("invalid Proxmox storage flag")
	}
	return nil
}

func (r *Reader) inspectOnline(ctx context.Context, s *Snapshot, claims Claims) error {
	prefix := "/nodes/" + s.Node
	var status struct {
		Memory struct {
			Available *int64
			Free      *int64
		}
	}
	if err := r.get(ctx, prefix+"/status", &status); err != nil {
		return err
	}
	memory := status.Memory.Available
	if memory == nil {
		memory = status.Memory.Free
	}
	if memory == nil || *memory < 0 {
		return fmt.Errorf("missing usable Proxmox memory statistics")
	}
	s.Memory = max(0, int(*memory/(1<<20))-claims.Memory)

	var interfaces []struct {
		CIDR, Address, Method string
		Netmask               json.RawMessage
	}
	if err := r.get(ctx, prefix+"/network", &interfaces); err != nil {
		return err
	}
	for _, iface := range interfaces {
		cidr := iface.CIDR
		if cidr == "" && iface.Address != "" && len(iface.Netmask) != 0 {
			mask := strings.Trim(string(iface.Netmask), "\"")
			if ip := net.ParseIP(mask).To4(); ip != nil {
				bits, width := net.IPMask(ip).Size()
				if width != 32 {
					return fmt.Errorf("invalid Proxmox interface netmask")
				}
				mask = strconv.Itoa(bits)
			}
			cidr = iface.Address + "/" + mask
		}
		if cidr == "" && iface.Address == "" && iface.Method != "dhcp" {
			continue
		}
		p, err := netip.ParsePrefix(cidr)
		if err != nil || !p.Addr().Is4() {
			return fmt.Errorf("Proxmox interface has no known IPv4 prefix")
		}
		s.Addresses = append(s.Addresses, p.Addr().String())
		s.Networks = append(s.Networks, p.Masked().String())
	}

	var stores []struct {
		Storage, Content string
		Active, Enabled  statusFlag
		Avail            *int64
	}
	if err := r.get(ctx, prefix+"/storage", &stores); err != nil {
		return err
	}
	for _, store := range stores {
		_, exists := s.Storage[store.Storage]
		usable := bool(store.Active && store.Enabled)
		if store.Storage == "" || exists || (usable && (store.Avail == nil || *store.Avail < 0)) {
			return fmt.Errorf("invalid Proxmox storage listing")
		}
		available := int64(0)
		if usable {
			available = max(0, *store.Avail/gib-claims.Disk)
		}
		content := []string{}
		for _, kind := range strings.Split(store.Content, ",") {
			if kind != "" {
				content = append(content, kind)
			}
		}
		slices.Sort(content)
		s.Storage[store.Storage] = Storage{Available: usable, Content: content, GiB: available}
	}
	return nil
}
