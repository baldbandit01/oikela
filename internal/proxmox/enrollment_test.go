package proxmox

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/gorilla/websocket"
)

func TestNativeEnrollmentUsesSeparateScopedIdentities(t *testing.T) {
	target := EnrollmentTarget{Origin: "https://provider.example", Node: "node", VMID: 9913, Zone: "zone", Bridge: "dev", DiskStorage: "disks", ImageStorage: "staging"}
	var writes []string
	currentUser := ""
	rolePrivileges := map[string]string{}
	grants := map[string]map[string]int{}
	r := &Reader{origin: target.Origin, ticket: "PVE:fixture", csrf: "fixture", client: &http.Client{
		Transport: rehearsalTransport(func(req *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			var data any
			switch req.URL.Path {
			case "/api2/json/access/permissions":
				data = grants
			case "/api2/json/access/users", "/api2/json/access/roles", "/api2/json/access/acl":
				if err := req.ParseForm(); err != nil {
					t.Fatal(err)
				}
				if req.Header.Get("CSRFPreventionToken") != "fixture" {
					t.Fatal("missing provider CSRF for administrator session")
				}
				writes = append(writes, req.URL.Path)
				switch req.URL.Path {
				case "/api2/json/access/users":
					currentUser = req.Form.Get("userid")
				case "/api2/json/access/roles":
					rolePrivileges[req.Form.Get("roleid")] = req.Form.Get("privs")
				case "/api2/json/access/acl":
					if req.Method != http.MethodPut {
						t.Fatal("ACL must use PUT")
					}
					if req.Form.Get("tokens") != "" {
						if req.Form.Get("tokens") != currentUser+"!controller" {
							t.Fatal("ACL assigned to unrelated identity")
						}
						path := req.Form.Get("path")
						grants[path] = map[string]int{}
						for _, privilege := range strings.Fields(rolePrivileges[req.Form.Get("roles")]) {
							if req.Form.Get("propagate") == "1" {
								grants[path][privilege] = 1
							} else {
								grants[path][privilege] = 0
							}
						}
					}
				}
			default:
				if !strings.HasSuffix(req.URL.Path, "/token/controller") || req.Method != http.MethodPost {
					t.Fatalf("unexpected request %s %s", req.Method, req.URL.Path)
				}
				_ = req.ParseForm()
				if req.Form.Get("privsep") != "1" {
					t.Fatal("token must have privilege separation")
				}
				writes = append(writes, req.URL.Path)
				data = map[string]string{"full-tokenid": currentUser + "!controller", "value": "fixture-secret"}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
			return w.Result(), nil
		}),
	}}
	ctx := context.Background()
	var journal []string
	commit := func(detail string) error {
		journal = append(journal, detail)
		return nil
	}
	for _, candidate := range []struct {
		name   string
		grants []Grant
	}{{"audit-fixture", target.AuditGrants()}, {"work-fixture", target.ManagementGrants()}} {
		grants = map[string]map[string]int{}
		token, err := r.CreateIdentity(ctx, candidate.name, candidate.grants, commit)
		if err != nil || token != "oikela-"+candidate.name+"@pve!controller=fixture-secret" {
			t.Fatalf("failed to create scoped identity: %v", err)
		}
		if err := r.VerifyGrants(ctx, candidate.grants); err != nil {
			t.Fatal(err)
		}
		if candidate.name == "audit-fixture" {
			grants["/vms/101"] = map[string]int{"VM.Audit": 1}
			if err := r.VerifyGrants(ctx, candidate.grants); err != nil {
				t.Fatalf("rejected inherited inventory permission: %v", err)
			}
			grants["/vms/101"]["VM.Console"] = 0
		} else {
			grants["/vms/101"] = map[string]int{"VM.Audit": 0}
		}
		if err := r.VerifyGrants(ctx, candidate.grants); err == nil {
			t.Fatal("accepted permissions beyond the reviewed identity")
		}
		delete(grants, "/vms/101")
		grants["/"] = map[string]int{"Permissions.Modify": 1}
		if err := r.VerifyGrants(ctx, candidate.grants); err == nil {
			t.Fatal("accepted unexpected permission delegation")
		}
	}
	if len(journal) != len(writes) || strings.Contains(strings.Join(journal, "\n"), "fixture-secret") {
		t.Fatal("the journal must cover all confirmed writes without credential values")
	}
}

func TestExampleEnrollmentPermissionProjection(t *testing.T) {
	target := EnrollmentTarget{Node: "pve-example", VMID: 101, Zone: "labzone", Bridge: "labdev",
		DiskStorage: "local-zfs", ImageStorage: "oikela-dev-images"}
	for _, fixture := range []struct {
		name, response string
		grants         []Grant
	}{
		{"audit", `{
		  "/nodes/pve-example":{"Sys.Audit":0},
		  "/storage/local-zfs":{"Datastore.Audit":0},
		  "/storage/oikela-dev-images":{"Datastore.Audit":0},
		  "/vms":{"VM.Audit":1},
		  "/vms/101":{"VM.Audit":1}
		}`, target.AuditGrants()},
		{"workload", `{
		  "/sdn/zones/labzone/labdev":{"SDN.Use":0},
		  "/storage/local-zfs":{"Datastore.AllocateSpace":0},
		  "/storage/oikela-dev-images":{"Datastore.AllocateTemplate":0,"Datastore.Audit":0},
		  "/vms/101":{"VM.Allocate":0,"VM.Audit":0,"VM.Config.CPU":0,"VM.Config.Cloudinit":0,
		    "VM.Config.Disk":0,"VM.Config.HWType":0,"VM.Config.Memory":0,"VM.Config.Network":0,
		    "VM.Config.Options":0,"VM.Console":0,"VM.PowerMgmt":0}
		}`, target.ManagementGrants()},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			r := &Reader{origin: "https://provider.example", client: &http.Client{
				Transport: rehearsalTransport(func(_ *http.Request) (*http.Response, error) {
					w := httptest.NewRecorder()
					_, _ = io.WriteString(w, `{"data":`+fixture.response+`}`)
					return w.Result(), nil
				}),
			}}
			if err := r.VerifyGrants(context.Background(), fixture.grants); err != nil {
				t.Fatalf("rejected the reviewed scope: %v", err)
			}
		})
	}
}

func TestNativeUploadBindsChecksumAndDoesNotReplaceExistingVolume(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "image")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString("fixture-image"); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	review := WorkloadReview{
		Plan:        WorkloadPlan{Node: "node", ImageStorage: "staging", ImageChecksum: strings.Repeat("a", 128)},
		ImageVolume: "staging:import/unique.qcow2",
	}
	exists, uploads := false, 0
	r := &Reader{origin: "https://provider.example", token: "job@pve!controller=fixture", client: &http.Client{
		Transport: rehearsalTransport(func(req *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			if req.Method == http.MethodGet {
				data := []map[string]string{}
				if exists {
					data = append(data, map[string]string{"volid": review.ImageVolume})
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
				return w.Result(), nil
			}
			uploads++
			if req.Header.Get("Authorization") != "PVEAPIToken="+rTokenFixture ||
				req.URL.Path != "/api2/json/nodes/node/storage/staging/upload" || req.ContentLength <= 0 {
				t.Fatal("unexpected scoped upload request")
			}
			if err := req.ParseMultipartForm(1024); err != nil {
				t.Fatal(err)
			}
			image, header, err := req.FormFile("filename")
			if err != nil {
				t.Fatal(err)
			}
			defer image.Close()
			content, _ := io.ReadAll(image)
			if string(content) != "fixture-image" || header.Filename != "unique.qcow2" ||
				req.FormValue("checksum") != review.Plan.ImageChecksum ||
				req.FormValue("checksum-algorithm") != "sha512" || req.FormValue("content") != "import" {
				t.Fatal("upload omitted reviewed bytes, file name, content, or digest")
			}
			_, _ = io.WriteString(w, `{"data":"UPID:node:upload"}`)
			return w.Result(), nil
		}),
	}}
	if _, err := r.uploadVM(context.Background(), review, file); err != nil {
		t.Fatal(err)
	}
	exists = true
	if _, err := r.uploadVM(context.Background(), review, file); err == nil || uploads != 1 {
		t.Fatal("replaced an existing staging volume")
	}
}

const rTokenFixture = "job@pve!controller=fixture"

func TestNativeVMStaticAllocation(t *testing.T) {
	used := map[netip.Addr]bool{netip.MustParseAddr("192.0.2.2"): true}
	address, err := SelectStaticIPv4("192.0.2.0/28", "192.0.2.1", "", "192.0.2.3, 192.0.2.4/30", used)
	if err != nil || address != "192.0.2.8/28" {
		t.Fatalf("selected %q: %v", address, err)
	}
	if _, err := SelectStaticIPv4("192.0.2.0/28", "192.0.2.1", "192.0.2.2", "", used); err == nil {
		t.Fatal("accepted an address already in provider inventory")
	}
}

func TestNativeVMChecksStoppedConfigurationBeforeStart(t *testing.T) {
	const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm+cEO35wC/kv1bBm"
	for _, lostStart := range []bool{false, true} {
		p := WorkloadPlan{
			Origin: "https://provider.example", Node: "node", Kind: "qemu",
			ImageURL:      "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
			ImageChecksum: strings.Repeat("a", 128), ImageStorage: "staging", VMID: 9913, Name: "trial",
			Storage: "disk", Zone: "zone", Bridge: "dev", Address: "192.0.2.21/24", Gateway: "192.0.2.1",
			Operator: "owner", PublicKey: key, OperationID: strings.Repeat("a", 24), Boot: true,
		}
		review, err := p.Review()
		if err != nil {
			t.Fatal(err)
		}
		const base = "/api2/json/nodes/node/qemu"
		var phase string
		checkedStopped, running, captured := false, false, false
		starts := 0
		r := &Reader{origin: p.Origin, token: rTokenFixture, client: &http.Client{
			Transport: rehearsalTransport(func(req *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				var data any
				switch req.URL.Path {
				case "/api2/json/nodes/node/storage":
					data = preparedVMStores()
				case "/api2/json/nodes/node/storage/staging/content":
					data = []any{}
					if phase == "waiting-upload" {
						data = []map[string]string{{"volid": review.ImageVolume}}
					}
				case "/api2/json/nodes/node/storage/staging/upload":
					if phase != "uploading" {
						t.Fatal("upload was not checkpointed")
					}
					data = "UPID:node:upload"
				case base:
					if phase != "creating" {
						t.Fatal("create was not checkpointed")
					}
					if err := req.ParseForm(); err != nil || req.PostForm.Encode() != review.Create.Encode() {
						t.Fatal("create was not bound to the reviewed request")
					}
					data = "UPID:node:create"
				case base + "/9913/config":
					data = map[string]any{"name": p.Name, "description": "Oikela operation " + p.OperationID, "cores": 2,
						"memory": "2048", "onboot": 0, "net0": "virtio,bridge=dev,firewall=1",
						"ipconfig0": "ip=" + p.Address + ",gw=" + p.Gateway, "ciuser": p.Operator,
						"boot": "order=scsi0", "serial0": "socket", "citype": "nocloud", "sshkeys": review.Create.Get("sshkeys"),
						"ide2": "disk:vm-9913-cloudinit,media=cdrom", "scsi0": "disk:vm-9913-disk-0"}
				case base + "/9913/status/current":
					status := "stopped"
					if running {
						status = "running"
					} else {
						checkedStopped = true
					}
					data = map[string]string{"status": status}
				case base + "/9913/status/start":
					if !checkedStopped || phase != "starting" {
						t.Fatal("start occurred before readback and checkpoint")
					}
					starts++
					running = true
					if lostStart {
						return nil, io.ErrUnexpectedEOF
					}
					data = "UPID:node:start"
				default:
					if !strings.HasPrefix(req.URL.Path, "/api2/json/nodes/node/tasks/UPID:node:") {
						t.Fatalf("unexpected native provider request %s", req.URL.Path)
					}
					data = map[string]string{"status": "stopped", "exitstatus": "OK"}
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
				return w.Result(), nil
			}),
		}}
		err = r.runNativeVM(context.Background(), p, review.Digest, t.TempDir(), func(next, _, hostKey string) error {
			phase = next
			if next == "verifying-guest" && hostKey != key {
				t.Fatal("trusted console key was not saved")
			}
			return nil
		}, func(_ context.Context, _ WorkloadPlan, dir string) (*os.File, error) {
			return os.CreateTemp(dir, "fixture-image")
		}, func(context.Context, WorkloadPlan) (string, error) {
			captured = true
			return key, nil
		})
		if starts != 1 || (err != nil) != lostStart || captured == lostStart {
			t.Fatalf("lostStart=%v, starts=%d, captured=%v: %v", lostStart, starts, captured, err)
		}
	}
}

func TestEnrollmentLoginTrustsSiteCA(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skip("sandbox blocks the local TLS fixture")
	}
	if err != nil {
		t.Fatal(err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			if request.Method != http.MethodPost || request.URL.Path != "/api2/json/access/ticket" {
				http.NotFound(w, request)
				return
			}
			_, _ = io.WriteString(w, `{"data":{"ticket":"PVE:fixture","CSRFPreventionToken":"fixture","username":"root@pam"}}`)
		}),
	}}
	server.StartTLS()
	t.Cleanup(server.Close)
	if _, err := OpenEnrollmentSession(context.Background(), server.URL, "root@pam", "fixture"); err == nil {
		t.Fatal("untrusted site certificate was accepted")
	}
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if _, err := OpenEnrollmentSessionWithCA(context.Background(), server.URL, "root@pam", "fixture", ca); err != nil {
		t.Fatalf("login using the configured site CA: %v", err)
	}
}

func TestResumeControllerPinsScopedTokenAndCapturesCompleteKey(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skip("sandbox blocks the local TLS/WebSocket fixture")
	}
	if err != nil {
		t.Fatal(err)
	}
	const token = "job@pve!controller=fixture"
	const hostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm+cEO35wC/kv1bBm"
	const task = "UPID:node:00000001:00000002:00000003:qmstart:9913:root@pam:"
	plan := WorkloadPlan{Origin: "https://" + listener.Addr().String(), Node: "node", Kind: "qemu",
		ImageURL:      "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
		ImageChecksum: strings.Repeat("a", 128), ImageStorage: "staging", VMID: 9913, Name: "trial",
		Storage: "disk", Zone: "zone", Bridge: "dev", Address: "192.0.2.21/24", Gateway: "192.0.2.1",
		Operator: "owner", PublicKey: hostKey, OperationID: strings.Repeat("a", 24), Boot: true, Controller: true}
	review, err := plan.Review()
	if err != nil {
		listener.Close()
		t.Fatal(err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			if request.Header.Get("Authorization") != "PVEAPIToken="+token {
				http.Error(w, "unexpected credential", http.StatusForbidden)
				return
			}
			if request.Method != http.MethodGet && request.URL.Path != "/api2/json/nodes/node/qemu/9913/termproxy" {
				t.Errorf("unexpected write during console recovery: %s %s", request.Method, request.URL.Path)
				http.Error(w, "unexpected write", http.StatusBadRequest)
				return
			}
			switch request.URL.Path {
			case "/api2/json/nodes/node/tasks/" + task + "/status":
				_, _ = io.WriteString(w, `{"data":{"status":"stopped","exitstatus":"OK"}}`)
			case "/api2/json/nodes/node/qemu/9913/config":
				_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
					"name": plan.Name, "description": "Oikela operation " + plan.OperationID, "cores": 2, "memory": "2048", "onboot": 0,
					"net0": "virtio,bridge=dev,firewall=1", "ipconfig0": "ip=" + plan.Address + ",gw=" + plan.Gateway, "ciuser": plan.Operator,
					"boot": "order=scsi0", "serial0": "socket", "citype": "nocloud", "sshkeys": review.Create.Get("sshkeys"),
					"ide2": "disk:vm-9913-cloudinit,media=cdrom", "scsi0": "disk:vm-9913-disk-0",
				}})
			case "/api2/json/nodes/node/qemu/9913/status/current":
				_, _ = io.WriteString(w, `{"data":{"status":"running"}}`)
			case "/api2/json/nodes/node/qemu/9913/termproxy":
				if err := request.ParseForm(); err != nil || request.Form.Get("serial") != "serial0" {
					http.Error(w, "unexpected serial selection", http.StatusBadRequest)
					return
				}
				_, _ = io.WriteString(w, `{"data":{"user":"job@pve!controller","ticket":"fixture+ticket","port":"5901"}}`)
			case "/api2/json/nodes/node/qemu/9913/vncwebsocket":
				if request.URL.Query().Get("vncticket") != "fixture+ticket" || request.URL.Query().Get("port") != "5901" {
					http.Error(w, "unexpected scoped ticket", http.StatusForbidden)
					return
				}
				upgrader := websocket.Upgrader{Subprotocols: []string{"binary"}}
				conn, err := upgrader.Upgrade(w, request, nil)
				if err != nil {
					t.Errorf("WebSocket upgrade failed: %v", err)
					return
				}
				defer conn.Close()
				_, auth, err := conn.ReadMessage()
				if err != nil || string(auth) != "job@pve!controller:fixture+ticket\n" {
					t.Error("incorrect terminal authentication frame")
					return
				}
				for _, frame := range []string{"OKboot\r\n-----BEGIN SSH HOST", " KEY KEYS-----\r\n" + hostKey,
					" comment\r\n-----END SSH HOST KEY KEYS-----\r\n"} {
					if err := conn.WriteMessage(websocket.BinaryMessage, []byte(frame)); err != nil {
						t.Error(err)
						return
					}
				}
			default:
				http.NotFound(w, request)
			}
		}),
	}}
	server.StartTLS()
	defer server.Close()
	r := &Reader{origin: server.URL, token: token, client: server.Client()}
	if _, err := r.RecoverControllerHostKey(context.Background(), plan, review.Digest, strings.Replace(task, ":9913:", ":9914:", 1), "", func(string) {}); err == nil {
		t.Fatal("accepted a different VM's start task")
	}
	report := func(message string) { t.Log(message) }
	if _, err := r.RecoverControllerHostKey(context.Background(), plan, review.Digest, task, "ssh-ed25519 bad", report); err == nil {
		t.Fatal("accepted an invalid public key")
	}
	if got, err := r.RecoverControllerHostKey(context.Background(), plan, review.Digest, task, hostKey+" fixture", report); err != nil || got != hostKey {
		t.Fatalf("trusted key recovery returned %q: %v", got, err)
	}
	got, err := r.RecoverControllerHostKey(context.Background(), plan, review.Digest, task, "", report)
	if err != nil || got != hostKey {
		t.Fatalf("unexpected console result %q: %v", got, err)
	}
}

func TestControllerEnrollmentDiscoveryUsesNativeProviderSession(t *testing.T) {
	origin, err := EnrollmentOrigin("pve.example")
	if err != nil || origin != "https://pve.example:8006" {
		t.Fatalf("unexpected guided origin %q: %v", origin, err)
	}
	if _, err := EnrollmentOrigin("http://pve.example"); err == nil {
		t.Fatal("unsecured provider login was accepted")
	}
	reader := &Reader{origin: origin, ticket: "PVE:fixture", csrf: "fixture", username: "root@pam", client: &http.Client{
		Transport: rehearsalTransport(func(request *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			if request.Method != http.MethodGet {
				t.Fatalf("discovery wrote to the provider: %s", request.Method)
			}
			cookie, err := request.Cookie("PVEAuthCookie")
			if err != nil || cookie.Value != "PVE:fixture" {
				t.Fatal("discovery did not use the administrator session")
			}
			var data string
			switch request.URL.Path {
			case "/api2/json/nodes":
				data = `[{"node":"lab","status":"online"},{"node":"offline","status":"offline"}]`
			case "/api2/json/nodes/lab/network":
				data = `[{"iface":"vmbr0","type":"bridge","active":1},{"iface":"eth0","type":"eth","active":1}]`
			case "/api2/json/cluster/sdn/vnets":
				data = `[{"vnet":"labdev","zone":"labzone"}]`
			case "/api2/json/cluster/nextid":
				data = "100"
			default:
				t.Fatalf("unexpected request: %s", request.URL.Path)
			}
			_, _ = io.WriteString(w, `{"data":`+data+`}`)
			return w.Result(), nil
		}),
	}}
	ctx := context.Background()
	nodes, err := reader.OnlineNodes(ctx)
	if err != nil || len(nodes) != 1 || nodes[0] != "lab" {
		t.Fatalf("unexpected node choices: %v %v", nodes, err)
	}
	networks, err := reader.GuestNetworks(ctx, "lab")
	if err != nil || len(networks) != 2 || networks[0].Zone != "localnetwork" || networks[1].Zone != "labzone" {
		t.Fatalf("unexpected network choices: %v %v", networks, err)
	}
	id, err := reader.NextVMID(ctx)
	if err != nil || id != 100 {
		t.Fatalf("unexpected provider VM ID %d: %v", id, err)
	}
}

func TestDiscoverNetworkDistinguishesBridgeAddressFromSubnet(t *testing.T) {
	r := &Reader{origin: "https://provider.example", ticket: "PVE:fixture", client: &http.Client{
		Transport: rehearsalTransport(func(req *http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			w.Header().Set("Content-Type", "application/json")
			w.WriteString(`{"data":[{"iface":"vmbr0","cidr":"192.0.2.30/24","gateway":"192.0.2.1"}]}`)
			return w.Result(), nil
		}),
	}}
	for zone, want := range map[string]string{"localnetwork": "192.0.2.30", "zone": ""} {
		got := r.DiscoverNetwork(t.Context(), "home", GuestNetwork{Zone: zone, Bridge: "vmbr0"})
		if got.CIDR != "192.0.2.0/24" || got.BridgeAddress != want {
			t.Fatalf("%s discovery: %+v", zone, got)
		}
		if b, err := json.Marshal(got); err != nil || strings.Contains(string(b), "192.0.2.30") {
			t.Fatal("the live interface address must stay out of stored hints")
		}
	}
}
