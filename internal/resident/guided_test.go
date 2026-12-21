package resident

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"oikela/internal/proxmox"
)

func TestVisibleProxmoxHostAddress(t *testing.T) {
	const origin = "https://192.0.2.31:8006"
	for _, test := range []struct {
		name, bridge, address string
		want                  bool
	}{
		{"literal server IP with port", "192.0.2.30", "192.0.2.31", true},
		{"selected bridge", "192.0.2.30", "192.0.2.30", true},
		{"separate reserved address", "192.0.2.30", "192.0.2.20", false},
		{"missing address", "192.0.2.30", "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := visibleProxmoxHostAddress(origin, test.bridge, test.address); got != test.want {
				t.Fatalf("visible host address = %t, want %t", got, test.want)
			}
		})
	}
}

func TestGuidedSetupConnectsPreparedHardware(t *testing.T) {
	target := proxmox.EnrollmentTarget{Node: "home", VMID: 101, Zone: "localnetwork",
		Bridge: "vmbr0", DiskStorage: "disks", ImageStorage: "images"}
	grants := func(items []proxmox.Grant) map[string]map[string]int {
		result := make(map[string]map[string]int)
		for _, item := range items {
			result[item.Path] = make(map[string]int)
			for _, privilege := range item.Privileges {
				if item.Path == "/vms" {
					result[item.Path][privilege] = 1
				} else {
					result[item.Path][privilege] = 0
				}
			}
		}
		return result
	}
	dir := filepath.Join(t.TempDir(), "controller")
	interrupted := t.TempDir()
	var captured atomic.Bool
	var writes atomic.Int32
	var inactive, firewallChanged, hardwareChanged, bridgeMoved, imageSpaceUsed atomic.Bool
	api := &httptest.Server{Listener: loopbackTestListener(t), Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api2/json")
		var data any
		switch {
		case r.Method == "POST" && path == "/access/ticket":
			data = map[string]string{"ticket": "PVE:fixture", "username": "root@pam", "CSRFPreventionToken": "provider-csrf"}
		case r.Method == "GET" && path == "/nodes":
			data = json.RawMessage(`[{"node":"home","status":"online"}]`)
		case r.Method == "GET" && path == "/nodes/home/storage":
			if hardwareChanged.Load() {
				data = json.RawMessage(`[{"storage":"new-disks","type":"lvmthin","content":"images","active":1,"enabled":1,"avail":21474836480},{"storage":"images","type":"dir","content":"import","active":1,"enabled":1,"avail":8589934592}]`)
			} else if imageSpaceUsed.Load() {
				data = json.RawMessage(`[{"storage":"disks","type":"lvmthin","content":"images","active":1,"enabled":1,"avail":21474836480},{"storage":"images","type":"dir","content":"import","active":1,"enabled":1,"avail":1}]`)
			} else {
				data = json.RawMessage(`[{"storage":"disks","type":"lvmthin","content":"images","active":1,"enabled":1,"avail":21474836480},{"storage":"images","type":"dir","content":"import","active":1,"enabled":1,"avail":8589934592}]`)
			}
		case r.Method == "GET" && path == "/nodes/home/network":
			// Real PVE hides local bridges from identities without SDN.Use
			// or SDN.Audit, even when they can read the node itself.
			if strings.HasPrefix(r.Header.Get("Authorization"), "PVEAPIToken=oikela-audit-") {
				data = []map[string]any{}
				break
			}
			bridge := "vmbr0"
			if hardwareChanged.Load() {
				bridge = "vmbr1"
			}
			bridgeAddress := "192.0.2.30/24"
			if bridgeMoved.Load() {
				bridgeAddress = "192.0.2.20/24"
			}
			data = []map[string]any{{"iface": bridge, "type": "bridge", "active": !inactive.Load(),
				"cidr": bridgeAddress, "gateway": "192.0.2.1"}}
		case r.Method == "GET" && path == "/nodes/home/firewall/options":
			data = map[string]any{"digest": "fixture-firewall", "disabled": false}
		case r.Method == "GET" && path == "/nodes/home/firewall/rules":
			data = []map[string]any{}
			if firewallChanged.Load() {
				data = []map[string]any{{"pos": 0, "action": "DROP", "type": "in"}}
			}
		case r.Method == "GET" && path == "/cluster/resources":
			data = json.RawMessage(`[{"vmid":102,"node":"home","type":"qemu"}]`)
		case r.Method == "GET" && path == "/nodes/home/qemu/102/config":
			data = map[string]string{"ipconfig0": "ip=192.0.2.21/24,gw=192.0.2.1"}
		case r.Method == "GET" && path == "/nodes/home/qemu/101/config":
			data = map[string]any{} // Read-only reconciliation cannot confirm this unfinished guest.
		case r.Method == "GET" && (path == "/cluster/sdn/vnets" || path == "/cluster/sdn/zones"):
			data = json.RawMessage(`[]`)
		case r.Method == "GET" && path == "/cluster/sdn/vnets/ovdddddd/subnets":
			data = json.RawMessage(`[]`)
		case r.Method == "GET" && path == "/cluster/nextid":
			data = "101"
		case r.Method == "GET" && path == "/access/permissions":
			scope := r.URL.Query().Get("path")
			token := r.Header.Get("Authorization")
			switch {
			case scope != "":
				data = map[string]map[string]int{scope: {"Sys.Modify": 1, "Realm.AllocateUser": 1, "User.Modify": 1, "Permissions.Modify": 1}}
			case strings.HasPrefix(token, "PVEAPIToken=oikela-audit-"):
				if captured.CompareAndSwap(false, true) {
					// Copy only the durable journal after the last ACL write,
					// before either credential has been saved.
					journal, err := os.ReadFile(filepath.Join(dir, providerStateFile))
					if err != nil || strings.Contains(string(journal), "fixture-password") || strings.Contains(string(journal), "fixture-token-value") || atomicWrite(filepath.Join(interrupted, providerStateFile), journal) != nil {
						t.Error("could not preserve a credential-free interrupted enrollment")
					}
				}
				data = grants(target.AuditGrants())
			case strings.HasPrefix(token, "PVEAPIToken=oikela-work-"):
				data = grants(target.ManagementGrants())
			default:
				t.Errorf("unexpected permissions request")
				w.WriteHeader(403)
				return
			}
		case r.Method == "POST" && strings.HasSuffix(path, "/token/controller"):
			writes.Add(1)
			user := strings.TrimSuffix(strings.TrimPrefix(path, "/access/users/"), "/token/controller")
			data = map[string]string{"full-tokenid": user + "!controller", "value": "fixture-token-value"}
		case r.Method == "POST" && (path == "/access/users" || path == "/access/roles"),
			r.Method == "PUT" && path == "/access/acl":
			writes.Add(1)
		default:
			t.Errorf("unexpected provider request: %s %s", r.Method, path)
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	})}}
	api.StartTLS()
	defer api.Close()

	c := openFixture(t, dir)
	defer func() { _ = c.Close() }()
	target.Origin = api.URL
	preferences, err := json.Marshal(proxmox.EnrollmentPreferences{
		EnrollmentTarget: target,
		ProviderCA:       pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(dir, "storage-preferences.json"), preferences); err != nil {
		t.Fatal(err)
	}
	provider, err := openProvider(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { provider.cancel() }()

	if origin := provider.view("", nil).Defaults.Get("origin"); origin != target.Origin {
		t.Fatalf("installer-discovered hardware address lost before discovery: %q", origin)
	}
	code, err := PrepareClaim(dir)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("OIKELA_GUIDED_BROWSER") != "" {
		listener := loopbackTestListener(t)
		host := listener.Addr().String()
		assets, err := os.ReadFile("../operatorpreview/preview.css")
		if err != nil {
			t.Fatal(err)
		}
		app := &httptest.Server{Listener: listener, Config: &http.Server{
			Handler: handlerWithProvider(c, provider, host, "", "fixture", "../../brand/dist", assets),
		}}
		app.Start()
		defer app.Close()
		cmd := exec.Command("node", "guided_browser.mjs", app.URL)
		cmd.Env = append(os.Environ(), "OIKELA_FIXTURE_CLAIM="+code)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("browser journey: %v\n%s", err, output)
		} else {
			t.Logf("%s", output)
		}
	} else {
		const host = "localhost:18794"
		handler := handlerWithProvider(c, provider, host, "", "fixture", "", nil)
		var session *http.Cookie
		send := func(method, path string, form url.Values) *httptest.ResponseRecorder {
			req := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(form.Encode()))
			req.Header.Set("Origin", "http://"+host)
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if session != nil {
				req.AddCookie(session)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec
		}
		post := func(path string, form url.Values, next string) {
			t.Helper()
			form.Set("csrf", "fixture")
			res := send("POST", path, form)
			if res.Code != 303 || res.Header().Get("Location") != next {
				t.Fatalf("%s returned %d and redirected to %q\n%s", path, res.Code, res.Header().Get("Location"), res.Body)
			}
		}
		claim := send("POST", "/claim", url.Values{"code": {code}})
		password := regexp.MustCompile(`<code>([a-f0-9]{64})</code>`).FindStringSubmatch(claim.Body.String())
		if claim.Code != 200 || len(password) != 2 {
			t.Fatal("claim did not return setup recovery")
		}
		login := send("POST", "/auth/local", url.Values{"csrf": {"fixture"}, "password": {password[1]}})
		if cookies := login.Result().Cookies(); login.Code != 303 || login.Header().Get("Location") != "/setup" || len(cookies) != 1 {
			t.Fatal("setup sign-in failed")
		} else {
			session = cookies[0]
		}

		connect := send("GET", "/setup", nil)
		if connect.Header().Get("Location") != "/proxmox/setup/connect" {
			t.Fatal("setup did not resume at the next required action")
		}
		page := send("GET", "/proxmox/setup/connect", nil)
		for _, cue := range []string{"address you use to open Proxmox", "before signing in", "Existing Proxmox password", "root@pam", "Oikela sign-in or recovery password", "never saves the password", "two limited access tokens"} {
			if page.Code != 200 || !strings.Contains(page.Body.String(), cue) {
				t.Fatalf("missing Connect guidance %q", cue)
			}
		}
		post("/proxmox/setup/connect", url.Values{"action": {"discover"}, "method": {"create"}, "origin": {api.URL},
			"bootstrap_user": {"root@pam"}, "bootstrap_password": {"fixture-password"}}, "/proxmox/setup/placement")
		// Advance only the provider clock. Oikela sign-in remains current.
		expire := func() {
			t.Helper()
			provider.mu.Lock()
			defer provider.mu.Unlock()
			deadline := provider.draft.expires
			if deadline.IsZero() || hardwareAuthorizationLifetime != 5*time.Minute {
				t.Fatal("unexpected hardware access deadline")
			}
			provider.expireConnection(deadline.Add(-time.Nanosecond))
			if provider.draft == nil {
				t.Fatal("authorization expired early")
			}
			provider.expireConnection(deadline)
			if provider.draft != nil {
				t.Fatal("authorization retained after deadline")
			}
		}
		reconnect := func() string {
			t.Helper()
			post("/proxmox/setup/connect", url.Values{"action": {"discover"}, "method": {"create"}, "origin": {api.URL}, "bootstrap_user": {"root@pam"}, "bootstrap_password": {"fixture-password"}}, "/proxmox/setup/placement")
			return provider.view("", nil).Draft.ID
		}
		draft := provider.view("", nil).Draft.ID
		placement := send("GET", "/proxmox/setup/placement", nil)
		targetLabel := "Connected to Proxmox at <strong>" + api.URL + "</strong>. Selected computer <strong>home</strong>"
		if placement.Code != 200 || !strings.Contains(placement.Body.String(), targetLabel) || !strings.Contains(placement.Body.String(), "Choose another server") || strings.Contains(placement.Body.String(), "fixture-password") {
			t.Fatal("placement must identify the server and allow correction without exposing credentials")
		}
		change := url.Values{"action": {"change-server"}, "draft": {draft}, "csrf": {"fixture"}}
		operation := strings.Repeat("d", 24)
		allocation := netip.MustParsePrefix("172.30.249.0/28")
		segment, err := proxmox.PlanManagedSegment("home", operation, allocation, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		intent := proxmox.ManagedHostIntent{Node: "home", Operation: operation, Allocation: allocation, VMID: 101}
		var hostPhase atomic.Value
		hostPhase.Store("not-started")
		managedHostServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request proxmox.ManagedHostRequest
			if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&request) != nil || request.Intent != intent {
				w.WriteHeader(http.StatusConflict)
				return
			}
			phase := hostPhase.Load().(string)
			if request.Action == "cancel" && phase == "awaiting-access" {
				phase = "rolled-back"
				hostPhase.Store(phase)
			} else if request.Action != "status" {
				w.WriteHeader(http.StatusConflict)
				return
			}
			result := proxmox.ManagedHostResult{Intent: intent, Phase: phase}
			if phase != "not-started" {
				result.Plan, result.Deadline = segment, time.Now().Add(time.Minute)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(result)
		}))
		defer managedHostServer.Close()
		certificate := managedHostServer.TLS.Certificates[0]
		privateKey, err := x509.MarshalPKCS8PrivateKey(certificate.PrivateKey)
		if err != nil {
			t.Fatal(err)
		}
		certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate[0]})
		connection := proxmox.ManagedHostConnection{Origin: managedHostServer.URL, HostCertificate: certPEM, ControllerCertificate: certPEM,
			ControllerKey: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKey}), Intent: intent}
		connectionJSON, err := json.Marshal(connection)
		if err != nil || atomicWrite(filepath.Join(dir, managedHostConnectionFile), connectionJSON) != nil {
			t.Fatal("could not prepare synthetic managed host")
		}
		previewForm := url.Values{"action": {"preview-managed-network"}, "draft": {draft}, "delegated_network": {allocation.String()}}
		post("/proxmox/setup/placement", previewForm, "/proxmox/setup/placement")
		if current := provider.view("", nil).Draft; current.ManagedHostPhase != "not-started" || current.ManagedOperation != operation || current.ManagedPreview == nil || *current.ManagedPreview != segment {
			t.Fatal("fresh host status did not produce the reviewed local plan")
		}
		managedDir := filepath.Join(t.TempDir(), "managed-placement")
		if err := os.Mkdir(managedDir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := atomicWrite(filepath.Join(managedDir, managedHostConnectionFile), connectionJSON); err != nil {
			t.Fatal(err)
		}
		provider.mu.Lock()
		managedDraft := *provider.draft
		provider.mu.Unlock()
		managed := &providerControl{dir: managedDir, draft: &managedDraft}
		if err := managed.selectProviderSite(context.Background(), url.Values{"draft": {draft}, "vmid": {"101"}, "disk_storage": {"disks"}, "network_choice": {"managed"}, "reservation_reviewed": {"yes"}}); err != nil ||
			managedDraft.Target.Zone != segment.Zone || managedDraft.Target.Bridge != segment.VNet || managedDraft.Target.DiskStorage != "disks" {
			t.Fatalf("fresh enrolled plan could not reach managed placement: %v", err)
		}
		failedLocal := send("POST", "/proxmox/setup/placement", url.Values{"action": {"preview-managed-network"}, "draft": {draft}, "csrf": {"fixture"}, "delegated_network": {"192.0.2.0/28"}})
		if failedLocal.Code != 409 {
			t.Fatal("invalid local network review was accepted")
		}
		if current := provider.view("", nil).Draft; current.ManagedHostPhase != "not-started" || current.ManagedOperation != operation || current.ManagedPreview == nil || *current.ManagedPreview != segment {
			t.Fatal("failed local review discarded the enrolled operation")
		}
		hostPhase.Store("awaiting-access")
		post("/proxmox/setup/placement", previewForm, "/proxmox/setup/placement")
		failedPreview := send("POST", "/proxmox/setup/placement", url.Values{"action": {"preview-managed-network"}, "draft": {draft}, "csrf": {"fixture"}, "delegated_network": {"not-a-range"}})
		if failedPreview.Code != 409 || !strings.Contains(failedPreview.Body.String(), "unsettled managed network") ||
			!strings.Contains(failedPreview.Body.String(), "Remove trial network") || strings.Contains(failedPreview.Body.String(), "Choose another server") {
			t.Fatal("failed preview lost the unsettled trial warning or recovery action")
		}
		if changedNode := send("POST", "/proxmox/setup/placement", url.Values{"action": {"select-node"}, "draft": {draft}, "csrf": {"fixture"}, "node": {"home"}}); changedNode.Code != 409 || !strings.Contains(changedNode.Body.String(), "remove the unsettled managed network trial") {
			t.Fatal("node reselection discarded an unsettled trial")
		}
		if current := provider.view("", nil).Draft; current == nil || current.ID != draft || current.ManagedHostPhase != "awaiting-access" || current.ManagedOperation != operation || current.ManagedPreview == nil || *current.ManagedPreview != segment {
			t.Fatal("failed retry changed the known managed operation")
		}
		if blocked := send("POST", "/proxmox/setup/placement", change); blocked.Code != 409 || strings.Contains(blocked.Body.String(), "Choose another server") {
			t.Fatal("an unsettled network trial allowed switching servers")
		}
		ordinary := url.Values{"action": {"select-site"}, "draft": {draft}, "csrf": {"fixture"}, "vmid": {"101"}, "disk_storage": {"disks"}, "network_choice": {"localnetwork/vmbr0"}}
		if blocked := send("POST", "/proxmox/setup/placement", ordinary); blocked.Code != 409 || !strings.Contains(blocked.Body.String(), "Remove trial network") || provider.view("", nil).Draft.Target.DiskStorage != "" {
			t.Fatal("ordinary placement hid the unsettled trial")
		}
		post("/proxmox/setup/placement", url.Values{"action": {"cancel-managed-network"}, "draft": {draft}, "operation": {operation}}, "/proxmox/setup/placement")
		if current := provider.view("", nil).Draft; current.ManagedHostPhase != "rolled-back" || current.ManagedOperation != operation {
			t.Fatal("synthetic host rollback was not confirmed")
		}
		post("/proxmox/setup/placement", ordinary, "/proxmox/setup/storage")
		post("/proxmox/setup/storage", change, "/proxmox/setup/connect")
		if provider.view("", nil).Draft != nil || writes.Load() != 0 {
			t.Fatal("switching servers retained a draft or wrote to the provider")
		}
		second := httptest.NewTLSServer(api.Config.Handler)
		defer second.Close()
		secondPreferences, err := json.Marshal(proxmox.EnrollmentPreferences{EnrollmentTarget: proxmox.EnrollmentTarget{Origin: second.URL}, ProviderCA: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: second.Certificate().Raw})})
		if err != nil || atomicWrite(filepath.Join(dir, "storage-preferences.json"), secondPreferences) != nil {
			t.Fatal("could not prepare the second synthetic server")
		}
		post("/proxmox/setup/connect", url.Values{"action": {"discover"}, "method": {"create"}, "origin": {second.URL}, "bootstrap_user": {"root@pam"}, "bootstrap_password": {"fixture-password"}}, "/proxmox/setup/placement")
		secondDraft := provider.view("", nil).Draft
		if secondDraft == nil || secondDraft.Target.Origin != second.URL || secondDraft.ID == draft || writes.Load() != 0 {
			t.Fatal("the confirmed rollback did not permit a distinct server")
		}
		post("/proxmox/setup/placement", url.Values{"action": {"change-server"}, "draft": {secondDraft.ID}}, "/proxmox/setup/connect")
		if err := atomicWrite(filepath.Join(dir, "storage-preferences.json"), preferences); err != nil {
			t.Fatal(err)
		}
		draft = reconnect()
		for _, stale := range []url.Values{change, {"action": {"discover"}, "csrf": {"fixture"}, "origin": {api.URL}}} {
			if send("POST", "/proxmox/setup/placement", stale).Code != 409 || provider.view("", nil).Draft.ID != draft || writes.Load() != 0 {
				t.Fatal("a stale tab replaced the current connection")
			}
		}
		expire()
		late := url.Values{"action": {"select-site"}, "csrf": {"fixture"}, "draft": {draft}, "vmid": {"107"}, "disk_storage": {"disks"}, "network_choice": {"localnetwork/vmbr0"}, "bootstrap_password": {"do-not-save"}}
		late.Set("network_choice", "unknown/bridge")
		if invalid := send("POST", "/proxmox/setup/placement", late); invalid.Code != 409 || strings.Contains(invalid.Body.String(), "saved your selection") {
			t.Fatal("accepted an unknown network")
		}
		late.Set("network_choice", "localnetwork/vmbr0")
		response := send("POST", "/proxmox/setup/placement", late)
		if response.Code != 409 || !strings.Contains(response.Body.String(), "saved your selection") || strings.Contains(response.Body.String(), "do-not-save") || writes.Load() != 0 {
			t.Fatal("late placement was not preserved safely")
		}
		if preferences, err := os.ReadFile(filepath.Join(dir, setupChoicesFile)); err != nil || strings.Contains(string(preferences), "do-not-save") {
			t.Fatal("unsafe late preference")
		}
		late.Set("vmid", "108")
		if send("POST", "/proxmox/setup/placement", late).Code != 409 || provider.view("", nil).Defaults.Get("vmid") != "107" {
			t.Fatal("duplicate submission changed saved placement")
		}
		// Reopen from disk with a new sign-in store. Neither the old cookie
		// nor saved preferences confer hardware authority.
		provider.cancel()
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
		c = openFixture(t, dir)
		resumed, err := openProvider(dir)
		if err != nil {
			t.Fatal(err)
		}
		provider = resumed
		handler = handlerWithProvider(c, provider, host, "", "fixture", "", nil)
		if send("POST", "/proxmox/setup/placement", late).Code != http.StatusUnauthorized {
			t.Fatal("old session survived restart")
		}
		session = nil
		login = send("POST", "/auth/local", url.Values{"csrf": {"fixture"}, "password": {password[1]}})
		if cookies := login.Result().Cookies(); login.Code != 303 || len(cookies) != 1 {
			t.Fatal("could not sign in after restart")
		} else {
			session = cookies[0]
		}
		if resumed := send("GET", "/proxmox/setup/connect", nil); resumed.Code != 200 || !strings.Contains(resumed.Body.String(), api.URL) || writes.Load() != 0 {
			t.Fatal("missing saved connection after restart")
		}
		hardwareChanged.Store(true)
		changedDraft := reconnect()
		changedHardware := provider.view("", nil).Draft
		if changedHardware.Preferences.DiskStorage != "disks" || changedHardware.Preferences.Bridge != "vmbr0" ||
			len(changedHardware.Disks) != 1 || changedHardware.Disks[0].ID != "new-disks" ||
			len(changedHardware.Networks) != 1 || changedHardware.Networks[0].Bridge != "vmbr1" || writes.Load() != 0 {
			t.Fatal("reconnection did not separate saved preferences from current eligible hardware")
		}
		placement = send("GET", "/proxmox/setup/placement", nil)
		if placement.Code != 200 || strings.Contains(placement.Body.String(), `<option value="disks"`) ||
			strings.Contains(placement.Body.String(), `<option value="localnetwork/vmbr0"`) {
			t.Fatal("stale disk or network remained an eligible option")
		}
		if rejected := send("POST", "/proxmox/setup/placement", url.Values{
			"action": {"select-site"}, "csrf": {"fixture"}, "draft": {changedDraft}, "vmid": {"107"},
			"disk_storage": {"disks"}, "network_choice": {"localnetwork/vmbr0"},
		}); rejected.Code != 409 || writes.Load() != 0 {
			t.Fatal("stale placement caused a hardware change")
		}
		hardwareChanged.Store(false)
		post("/proxmox/setup/placement", url.Values{"action": {"change-server"}, "draft": {changedDraft}}, "/proxmox/setup/connect")
		draft = reconnect()
		placement = send("GET", "/proxmox/setup/placement", nil)
		if !strings.Contains(placement.Body.String(), `required value="107"`) {
			t.Fatal("saved workload number not restored in placement")
		}
		post("/proxmox/setup/placement", url.Values{"action": {"preview-managed-network"}, "draft": {draft},
			"delegated_network": {"10.244.6.0/28"}}, "/proxmox/setup/placement")
		preview := send("GET", "/proxmox/setup/placement", nil)
		if preview.Code != 200 || !strings.Contains(preview.Body.String(), "10.244.6.2") || writes.Load() != 0 {
			t.Fatalf("managed network preview did not show the proposed address without changes: %d", preview.Code)
		}
		post("/proxmox/setup/placement", url.Values{"action": {"select-site"}, "draft": {draft}, "vmid": {"101"},
			"disk_storage": {"disks"}, "network_choice": {"localnetwork/vmbr0"}}, "/proxmox/setup/storage")
		expire()
		staged := send("POST", "/proxmox/setup/storage", url.Values{"action": {"select-staging"}, "csrf": {"fixture"}, "draft": {draft}, "image_storage": {"images"}})
		if staged.Code != 409 || !strings.Contains(staged.Body.String(), "saved your selection") || writes.Load() != 0 {
			t.Fatal("late storage did not preserve preference")
		}
		draft = reconnect()
		if provider.view("", nil).Draft.Preferences.ImageStorage != "images" {
			t.Fatal("lost staging preference")
		}
		post("/proxmox/setup/placement", url.Values{"action": {"select-site"}, "draft": {draft}, "vmid": {"101"}, "disk_storage": {"disks"}, "network_choice": {"localnetwork/vmbr0"}}, "/proxmox/setup/storage")
		post("/proxmox/setup/storage", url.Values{"action": {"select-staging"}, "draft": {draft}, "image_storage": {"images"}},
			"/proxmox/setup/review")
		if writes.Load() != 0 {
			t.Fatal("provider configuration changed before explicit approval")
		}
		// Simulate the temporary authorization timer expiring. The saved plan
		// remains a preference and must be reviewed under fresh authorization.
		expire()
		expired := send("POST", "/proxmox/setup/review", url.Values{
			"csrf": {"fixture"}, "action": {"enroll"}, "draft": {draft}, "image_storage": {"images"},
		})
		if expired.Code != http.StatusConflict || !strings.Contains(expired.Body.String(), `name="origin" placeholder="pve.example:8006" required value="`+api.URL+`"`) || writes.Load() != 0 {
			t.Fatal("returning after authorization expired lost the saved server on the reconnect form")
		}
		saved := provider.view("", nil)
		if saved.Defaults.Get("origin") != api.URL || saved.Defaults.Get("method") != "create" {
			t.Fatal("temporary authorization loss discarded the connection choices")
		}
		data, err := os.ReadFile(filepath.Join(dir, setupChoicesFile))
		if err != nil || strings.Contains(string(data), "fixture-password") || strings.Contains(string(data), "fixture-token-value") {
			t.Fatal("connection preferences did not preserve the credential boundary")
		}
		post("/proxmox/setup/connect", url.Values{"action": {"discover"}, "method": {"create"}, "origin": {api.URL},
			"bootstrap_user": {"root@pam"}, "bootstrap_password": {"fixture-password"}}, "/proxmox/setup/placement")
		fresh := provider.view("", nil).Draft
		if fresh.ID == draft || fresh.Preferences.DiskStorage != "disks" || fresh.Preferences.Bridge != "vmbr0" ||
			fresh.Preferences.ImageStorage != "images" || fresh.Preferences.VMID != 101 || writes.Load() != 0 {
			t.Fatal("reauthorization did not preserve choices or required review")
		}
		draft = fresh.ID
		post("/proxmox/setup/placement", url.Values{"action": {"select-site"}, "draft": {draft}, "vmid": {"101"},
			"disk_storage": {"disks"}, "network_choice": {"localnetwork/vmbr0"}}, "/proxmox/setup/storage")
		post("/proxmox/setup/storage", url.Values{"action": {"select-staging"}, "draft": {draft}, "image_storage": {"images"}},
			"/proxmox/setup/review")
		review := send("GET", "/proxmox/setup/review", nil)
		if review.Code != 200 || !strings.Contains(review.Body.String(), targetLabel) || !strings.Contains(review.Body.String(), "See exact permissions") {
			t.Fatal("review did not show the approved scope")
		}
		reviewed := regexp.MustCompile(`name="reviewed_scope" value="([^"]+)"`).FindStringSubmatch(review.Body.String())
		if len(reviewed) != 2 {
			t.Fatal("review did not bind approval to the visible scope")
		}
		approval := url.Values{"action": {"enroll"}, "draft": {draft}, "image_storage": {"images"}, "csrf": {"fixture"}}
		approval.Set("reviewed_scope", "stale")
		if rejected := send("POST", "/proxmox/setup/review", approval); rejected.Code != 409 || writes.Load() != 0 {
			t.Fatal("stale scope triggered provider writes")
		}
		approval.Set("reviewed_scope", reviewed[1])
		post("/proxmox/setup/review", approval, "/setup")
		if writes.Load() == 0 {
			t.Fatal("approval did not create credentials")
		}
		t.Run("recover with changed preferences", func(t *testing.T) {
			if err := atomicWrite(filepath.Join(interrupted, "storage-preferences.json"), []byte(`{"Origin":"https://other.example:8006"}`)); err != nil {
				t.Fatal(err)
			}
			restarted, err := openProvider(interrupted)
			if err != nil {
				t.Fatal(err)
			}
			defer restarted.cancel()
			plan, err := restarted.recoveryPlan()
			if err != nil || plan.Target != provider.credentials.Target || string(plan.providerCA) != string(provider.credentials.ProviderCA) {
				t.Fatalf("interrupted enrollment lost the approved server or certificate: %v", err)
			}
			if err := os.Remove(filepath.Join(interrupted, "storage-preferences.json")); err != nil {
				t.Fatal(err)
			}
			recorded := restarted.state.PendingSite
			if recorded == nil || provider.state.PendingSite != nil {
				t.Fatal("site should be held only during enrollment")
			}
			recorded.VMID++
			if _, err := restarted.recoveryPlan(); err == nil {
				t.Fatal("scope drift accepted")
			}
			recorded.VMID--
			form := url.Values{"audit_id": {plan.AuditTokenID}, "workload_id": {plan.WorkloadTokenID},
				"audit_value": {"fixture-recovery-audit"}, "workload_value": {"fixture-recovery-work"}, "recovery_scope": {plan.ReviewScope()}}
			before := writes.Load()
			if err := restarted.recoverEnrollment(t.Context(), form); err != nil {
				t.Fatal(err)
			}
			reopened, err := openProvider(interrupted)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.cancel()
			if reopened.credentials == nil || reopened.credentials.Target != plan.Target || reopened.state.EnrollmentPending || reopened.state.PendingSite != nil || writes.Load() != before {
				t.Fatal("recovery did not finish cleanly without repeating provider writes")
			}
			if err := reopened.recoverEnrollment(t.Context(), form); err == nil {
				t.Fatal("repeated enrollment accepted")
			}
		})
		checkpoint := send("GET", "/setup", nil)
		if body := checkpoint.Body.String(); checkpoint.Code != 200 ||
			!strings.Contains(body, "Hardware connection saved") || !strings.Contains(body, "still pending") ||
			strings.Contains(body, "fixture-token-value") {
			t.Fatal("checkpoint did not report the verified boundary safely")
		}
		if blocked := send("POST", "/proxmox", url.Values{"csrf": {"fixture"}, "action": {"review"}}); blocked.Code != 409 ||
			!strings.Contains(blocked.Body.String(), "complete the guided network check") {
			t.Fatal("workload review was able to bypass guided readiness")
		}
		providerWrites := writes.Load()
		body := checkpoint.Body.String()
		if !strings.Contains(body, "Don’t reuse either address") || !strings.Contains(body, "return here later") ||
			!regexp.MustCompile(`<details>\s*<summary>Advanced network settings`).MatchString(body) || strings.Contains(body, "Fixed address for this installation") {
			t.Fatal("initial setup should explain the reservation before showing manual controls")
		}
		post("/setup", url.Values{}, "/setup#readiness-result")
		if missing := send("GET", "/setup", nil); !strings.Contains(missing.Body.String(), "can’t confirm a reservation") || provider.view("", nil).State.SiteReadiness.Ready {
			t.Fatal("missing reservation should offer a safe retry")
		}
		post("/setup", url.Values{"address": {"192.0.2.30"}, "reserved": {"yes"}, "owner_checked": {"yes"},
			"reviewed_firewall": {provider.view("", nil).State.SiteReadiness.Firewall}}, "/setup#readiness-result")
		hostResult := provider.view("", nil).State.SiteReadiness
		hostHTML := send("GET", "/setup", nil).Body.String()
		if hostResult.Ready || hostResult.Input.Reserved || hostResult.Input.OwnerChecked ||
			!strings.Contains(hostHTML, "This address belongs to Proxmox") ||
			!strings.Contains(hostHTML, "reconfirm private management and console recovery for a corrected address") ||
			strings.Contains(hostHTML, "Owner confirmed") ||
			strings.Contains(hostHTML, `name="reserved" value="yes" checked`) ||
			strings.Contains(hostHTML, `name="owner_checked" value="yes" checked`) {
			t.Fatal("local bridge address passed validation or retained either confirmation")
		}
		correction := url.Values{"address": {"192.0.2.20"}, "reserved": {"yes"},
			"reviewed_firewall": {hostResult.Firewall}}
		post("/setup", correction, "/setup#readiness-result")
		corrected := provider.view("", nil).State.SiteReadiness
		if corrected.Ready || !corrected.Input.Reserved || corrected.Input.OwnerChecked ||
			strings.Contains(send("GET", "/setup", nil).Body.String(), "This address belongs to Proxmox") {
			t.Fatal("corrected address did not require fresh reservation and firewall review")
		}
		correction.Set("owner_checked", "yes")
		post("/setup", correction, "/setup#readiness-result")
		if confirmed := provider.view("", nil).State.SiteReadiness; !confirmed.Ready || !confirmed.Input.Reserved || !confirmed.Input.OwnerChecked {
			t.Fatal("explicit confirmation did not make the corrected address ready")
		}
		form := url.Values{"address": {"192.0.2.21"}, "reserved": {"yes"}, "owner_checked": {"yes"}}
		if rejected := send("POST", "/setup", form); rejected.Code != 403 {
			t.Fatal("accepted check without CSRF protection")
		}
		post("/setup", form, "/setup#readiness-result")
		conflict := send("GET", "/setup", nil)
		if body := conflict.Body.String(); !strings.Contains(body, "Your network needs a check") ||
			!strings.Contains(body, "Another guest already uses this address") || strings.Contains(body, "Review a test workload") {
			t.Fatal("conflicting address did not produce an actionable result")
		}
		form.Set("reviewed_firewall", provider.view("", nil).State.SiteReadiness.Firewall)
		form.Set("address", "192.0.2.20")
		form.Del("owner_checked")
		post("/setup", form, "/setup#readiness-result")
		if result := provider.view("", nil).State.SiteReadiness; result.Ready {
			t.Fatal("marked ready before the owner confirmed firewall and recovery")
		}
		form.Set("owner_checked", "yes")
		inactive.Store(true)
		post("/setup", form, "/setup#readiness-result")
		inactive.Store(false)
		if result := provider.view("", nil).State.SiteReadiness; result.Ready {
			t.Fatal("marked ready while the selected network was inactive")
		}
		post("/setup", form, "/setup#readiness-result")
		ready := send("GET", "/setup", nil)
		if body := ready.Body.String(); ready.Code != 200 || !strings.Contains(body, "Connection checks passed") ||
			!strings.Contains(body, "End-to-end connectivity still needs to be verified") || !strings.Contains(body, "Owner confirmed") {
			t.Fatal("passed results omitted the remaining connectivity boundary")
		}
		site := provider.view("", nil).State.SiteReadiness
		if !site.Ready || !site.Input.Reserved || !site.Input.OwnerChecked || site.Firewall == "" {
			t.Fatal("corrected address lacked fresh reservation and firewall confirmation")
		}
		imageSpaceUsed.Store(true)
		if provider.credentials.recheckSite(t.Context(), site, false) == nil || provider.credentials.recheckSite(t.Context(), site, true) != nil {
			t.Fatal("incorrect staging capacity before or after verified upload")
		}
		imageSpaceUsed.Store(false)
		bridgeMoved.Store(true)
		if err := provider.credentials.recheckSite(t.Context(), site, false); err == nil {
			t.Fatal("accepted an address acquired by the Proxmox host since review")
		}
		if writes.Load() != providerWrites {
			t.Fatal("address drift changed identity or ACL state")
		}
		bridgeMoved.Store(false)
		firewallChanged.Store(true)
		if err := provider.credentials.recheckSite(t.Context(), site, false); err == nil {
			t.Fatal("workload recheck accepted drift in the host firewall")
		}
		post("/setup", form, "/setup#readiness-result")
		changed := provider.view("", nil).State.SiteReadiness
		if changed.Ready || changed.Input.OwnerChecked {
			t.Fatal("a changed firewall retained the previous owner confirmation")
		}
		firewallChanged.Store(false)
		if err := provider.credentials.recheckSite(t.Context(), site, false); err != nil {
			t.Fatalf("recheck rejected an unchanged site: %v", err)
		}
		form.Set("reviewed_firewall", changed.Firewall)
		post("/setup", form, "/setup#readiness-result")
		form.Set("reviewed_firewall", provider.view("", nil).State.SiteReadiness.Firewall)
		post("/setup", form, "/setup#readiness-result")
		adopt := url.Values{"network_mode": {"adopt"}, "network_plan": {"192.0.2.20/24 192.0.2.1 192.0.2.100-192.0.2.200"},
			"owner_checked": {"yes"}, "adopt_reserved": {"yes"}, "reviewed_firewall": {provider.view("", nil).State.SiteReadiness.Firewall}}
		post("/setup", adopt, "/setup#readiness-result")
		result := provider.view("", nil).State.SiteReadiness
		if result.Ready || result.Input.Mode != "adopt" {
			t.Fatal("changing network mode did not require a fresh review")
		}
		adopt.Set("reviewed_firewall", result.Firewall)
		post("/setup", adopt, "/setup#readiness-result")
		result = provider.view("", nil).State.SiteReadiness
		if !result.Ready || result.Address != "192.0.2.20/24" || result.Input.Exclusions != "192.0.2.100-192.0.2.200" {
			t.Fatalf("adopted address plan was not verified and saved: %+v", result)
		}
		if got := send("GET", "/setup", nil); !strings.Contains(got.Body.String(), adopt.Get("network_plan")) {
			t.Fatal("returning to setup lost the imported network plan")
		}
		if writes.Load() != providerWrites {
			t.Fatal("independently managed readiness wrote provider configuration")
		}
		plan := proxmox.WorkloadPlan{
			Origin: api.URL, Node: "home", Kind: "qemu", ImageURL: "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
			ImageChecksum: strings.Repeat("a", 128), ImageStorage: "images", Address: "192.0.2.20/24", Gateway: "192.0.2.1", Operator: "owner",
			PublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm+cEO35wC/kv1bBm",
			Boot:      true, VMID: 101, Name: "trial", Storage: "disks", Zone: "localnetwork", Bridge: "vmbr0", OperationID: strings.Repeat("a", 24)}
		jobReview, err := plan.Review()
		if err != nil {
			t.Fatal(err)
		}
		for _, message := range []string{
			"The selected storage needs attention. Check that both locations are online, have enough free space and still allow the selected files. Return to Guided Setup before trying again.",
			"Oikela couldn’t confirm a single copy of the uploaded setup file. Check the previous upload before trying again.",
		} {
			provider.state.Job = &providerJob{Review: jobReview, Phase: "uploading", EnvironmentVerification: true}
			provider.state.Job.interrupt(&proxmox.StorageCheckError{Message: message})
			if err := provider.save(); err != nil {
				t.Fatal(err)
			}
			if page := send("GET", "/setup", nil); page.Code != 200 || !strings.Contains(page.Body.String(), message) {
				t.Fatal("guided setup hid the storage stop reason")
			}
			reloaded, err := openProvider(dir)
			if err != nil {
				t.Fatal(err)
			}
			reloadedHandler := handlerWithProvider(c, reloaded, host, "", "fixture", "", nil)
			auth := httptest.NewRequest("POST", "http://"+host+"/auth/local", strings.NewReader(url.Values{"csrf": {"fixture"}, "password": {password[1]}}.Encode()))
			auth.Header.Set("Origin", "http://"+host)
			auth.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			authResponse := httptest.NewRecorder()
			reloadedHandler.ServeHTTP(authResponse, auth)
			if authResponse.Code != http.StatusSeeOther || len(authResponse.Result().Cookies()) != 1 {
				t.Fatal("reload sign-in failed")
			}
			reloadedSession := authResponse.Result().Cookies()[0]
			read := func() string {
				request := httptest.NewRequest("GET", "http://"+host+"/setup", nil)
				request.AddCookie(reloadedSession)
				response := httptest.NewRecorder()
				reloadedHandler.ServeHTTP(response, request)
				if response.Code != 200 {
					t.Fatalf("reloaded setup returned %d", response.Code)
				}
				return response.Body.String()
			}
			if !strings.Contains(read(), message) {
				t.Fatal("reload hid the storage stop reason")
			}
			if err := reloaded.reconcileVM(t.Context()); err != nil || !strings.Contains(read(), message) || reloaded.state.Job.Status != "interrupted" || writes.Load() != providerWrites {
				t.Fatal("read-only environment check lost the storage reason or wrote provider state", err)
			}
			reloaded.cancel()
		}
	}
	reopened, err := openProvider(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.cancel()
	view := reopened.view("", nil)
	if view.Target == nil || *view.Target != target {
		t.Fatalf("verified connection did not survive reopening: %+v", view.Target)
	}
	if result := view.State.SiteReadiness; !result.matches(target) || !result.Ready || result.Address != "192.0.2.20/24" {
		t.Fatalf("readiness did not survive reopening: %+v", result)
	}
}

func TestConnectionResumeBeforePlacement(t *testing.T) {
	p, err := openProvider(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer p.cancel()
	const origin = "https://home.example:8006"
	target := proxmox.EnrollmentTarget{Origin: origin}
	p.draft = &providerDraft{ID: "initial", Target: target, Nodes: []string{"first", "second"}, Create: true, expires: time.Now().Add(-time.Second)}
	if err := p.saveConnectionChoices(p.draft); err != nil {
		t.Fatal(err)
	}
	if v := p.view("", nil); v.Draft != nil || v.Defaults.Get("vmid") != "" {
		t.Fatal("expired host form must not prefill an invalid zero workload number")
	}
	// The application checks the deadline even if the timer has not run yet.
	form := url.Values{"action": {"select-node"}, "draft": {"initial"}, "node": {"second"}}
	if err := p.action(t.Context(), form); err == nil || p.view("", nil).Defaults.Get("node") != "second" {
		t.Fatal("lost selected host")
	}
	// A new connection must not accept late forms from the previous one.
	p.draft = &providerDraft{ID: "new", Target: target, expires: time.Now().Add(time.Minute)}
	form.Set("node", "first")
	if err := p.action(t.Context(), form); err == nil || p.view("", nil).Defaults.Get("node") != "second" {
		t.Fatal("stale host form changed saved preferences")
	}
}
