package proxmox

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Single-writer coordinator experiment. Only the coordinator sees the key,
// approval and provider token. Device authority is a synthetic principal
// supplied by the harness, not a proposed authentication mechanism.
type lakeJournal struct {
	Plan                           WorkloadPlan
	Approval, Owner, Task, HostKey string
	History                        []string
}

func (j lakeJournal) phase() string { return j.History[len(j.History)-1] }

func readLake(dir string) (lakeJournal, error) {
	var j lakeJournal
	data, err := os.ReadFile(filepath.Join(dir, "journal"))
	if err != nil {
		return j, err
	}
	if err = json.Unmarshal(data, &j); err != nil {
		return j, err
	}
	review, err := j.Plan.Review()
	if err != nil || review.Digest != j.Approval || len(j.History) == 0 || j.Owner == "" {
		return j, errors.New("unverified plan")
	}
	return j, nil
}

func (j lakeJournal) save(dir string) error {
	data, err := json.Marshal(j)
	if err != nil {
		return err
	}
	temp := filepath.Join(dir, "pending")
	if err = os.WriteFile(temp, data, 0600); err != nil {
		return err
	}
	return os.Rename(temp, filepath.Join(dir, "journal"))
}

var errLakeRefresh = errors.New("refresh the operation before continuing")

// Every writer reloads the authoritative history, including delayed callbacks.
func lakeAdvance(dir, owner string, version int, phase, task, key string) error {
	j, err := readLake(dir)
	if err != nil {
		return err
	}
	if owner != j.Owner {
		return errors.New("wrong household")
	}
	if len(j.History) != version {
		return errLakeRefresh
	}
	j.History = append(j.History, phase)
	if task != "" {
		j.Task = task
	}
	j.HostKey = key
	return j.save(dir)
}

const lakeBase = "/api2/json/nodes/node/qemu"
const lakeStart = "UPID:node:00000001:00000002:00000003:qmstart:9913:root@pam:"
const lakeHost = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm+cEO35wC/kv1bBm"

// The fake provider retains one observable creation task. Real adapters
// must establish this association independently or stay stopped.
type lakeProvider struct {
	t                      *testing.T
	dir                    string
	review                 WorkloadReview
	upload, create, start  int
	requests               int
	operation, task        string
	loseResponse           bool
	onCreate               func()
	onLostStart            func()
	startReceipts          []lakeStartReceipt
	startStatusUnavailable bool
}

func (f *lakeProvider) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	f.requests++
	if req.Header.Get("Authorization") != "PVEAPIToken="+rTokenFixture {
		f.t.Fatal("provider request changed the coordinator grant")
	}
	j, err := readLake(f.dir)
	if err != nil || j.Approval != f.review.Digest {
		f.t.Fatal("provider contacted without approved intent")
	}
	p := f.review.Plan
	var data any
	switch req.Method + " " + req.URL.Path {
	case "GET /api2/json/nodes/node/storage":
		data = preparedVMStores()
	case "GET /api2/json/nodes/node/storage/staging/content":
		data = []any{}
		if f.upload > 0 {
			data = []map[string]string{{"volid": f.review.ImageVolume}}
		}
	case "POST /api2/json/nodes/node/storage/staging/upload":
		if j.phase() != "uploading" {
			f.t.Fatal("upload before intent")
		}
		f.upload++
		data = "UPID:node:upload"
	case "POST " + lakeBase:
		if j.phase() != "creating" || req.ParseForm() != nil || req.PostForm.Encode() != f.review.Create.Encode() {
			f.t.Fatal("unreviewed create")
		}
		f.create++
		f.operation = p.OperationID
		f.task = "UPID:node:create"
		f.onCreate()
		if f.loseResponse {
			return nil, io.ErrUnexpectedEOF
		}
		data = f.task
	case "GET " + lakeBase + "/9913/config":
		data = map[string]any{"name": p.Name, "description": "Oikela operation " + f.operation, "cores": 2, "memory": "2048", "onboot": 0, "net0": "virtio,bridge=dev,firewall=1", "ipconfig0": "ip=" + p.Address + ",gw=" + p.Gateway, "ciuser": p.Operator, "boot": "order=scsi0", "serial0": "socket", "citype": "nocloud", "sshkeys": f.review.Create.Get("sshkeys"), "ide2": "disk:vm-9913-cloudinit,media=cdrom", "scsi0": "disk:vm-9913-disk-0"}
	case "GET " + lakeBase + "/9913/status/current":
		status := "stopped"
		if f.start != 0 {
			status = "running"
		}
		data = map[string]string{"status": status}
	case "POST " + lakeBase + "/9913/status/start":
		if j.phase() != "starting" {
			f.t.Fatal("start before intent")
		}
		f.start++
		f.startReceipts = append(f.startReceipts, lakeStartReceipt{f.operation, lakeStart})
		if f.onLostStart != nil {
			f.onLostStart()
			return nil, io.ErrUnexpectedEOF
		}
		data = lakeStart
	case "GET /api2/json/nodes/node/tasks/UPID:node:upload/status", "GET /api2/json/nodes/node/tasks/UPID:node:create/status", "GET /api2/json/nodes/node/tasks/" + lakeStart + "/status":
		if f.startStatusUnavailable && strings.Contains(req.URL.Path, lakeStart) {
			return nil, io.ErrUnexpectedEOF
		}
		data = map[string]string{"status": "stopped", "exitstatus": "OK"}
	default:
		f.t.Fatal("unexpected provider request", req.URL.Path)
	}
	w := httptest.NewRecorder()
	if err := json.NewEncoder(w).Encode(map[string]any{"data": data}); err != nil {
		f.t.Fatal(err)
	}
	return w.Result(), nil
}

func (f *lakeProvider) reader() *Reader {
	return &Reader{origin: f.review.Plan.Origin, token: rTokenFixture, client: &http.Client{Transport: f}}
}

func (f *lakeProvider) reconcile(owner string) error {
	j, err := readLake(f.dir)
	if err != nil {
		return err
	}
	if owner != j.Owner || j.phase() != "creating" || f.task == "" || f.operation != j.Plan.OperationID {
		return errors.New("cannot identify pending creation")
	}
	r := f.reader()
	ctx := f.t.Context()
	if err = r.waitWorkloadTask(ctx, j.Plan.Node, f.task); err != nil {
		return err
	}
	target := fmt.Sprintf("/nodes/%s/qemu/%d", j.Plan.Node, j.Plan.VMID)
	if err = r.verifyStoppedWorkload(ctx, j.Plan, target); err != nil {
		return err
	}
	n := len(j.History)
	if err = lakeAdvance(f.dir, owner, n, "starting", f.task, ""); err != nil {
		return err
	}
	var task string
	if err = r.request(ctx, http.MethodPost, target+"/status/start", url.Values{}, &task); err != nil {
		return err
	}
	if err = lakeAdvance(f.dir, owner, n+1, "capturing-host-key", task, ""); err != nil {
		return err
	}
	key, err := r.RecoverControllerHostKey(ctx, j.Plan, j.Approval, task, lakeHost, func(string) {})
	if err != nil {
		return err
	}
	return lakeAdvance(f.dir, owner, n+2, "verifying-guest", task, key)
}

// This association is supplied by the fake provider. A VM number or
// running state alone cannot associate a start task with this operation.
type lakeStartReceipt struct{ operation, task string }

func (f *lakeProvider) reconcileStart(owner string) error {
	j, err := readLake(f.dir)
	if err != nil {
		return err
	}
	if owner != j.Owner || j.phase() != "starting" || len(f.startReceipts) != 1 ||
		f.startReceipts[0].operation != j.Plan.OperationID {
		return errors.New("cannot identify pending start")
	}
	task := f.startReceipts[0].task
	key, err := f.reader().RecoverControllerHostKey(f.t.Context(), j.Plan, j.Approval, task, lakeHost, func(string) {})
	if err != nil {
		return err
	}
	return lakeAdvance(f.dir, owner, len(j.History), "verifying-guest", task, key)
}

// Simulate independently authenticated devices on a private TLS endpoint.
// Only a non-secret projection can cross the device boundary.
type lakeView struct {
	Operation, Phase string
	VM, Revision     int
}

func lakeDiscovery(dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		j, err := readLake(dir)
		if err != nil {
			http.Error(w, "recovery required", 503)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+j.Owner {
			http.Error(w, "denied", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(lakeView{j.Plan.OperationID, j.phase(), j.Plan.VMID, len(j.History)})
	}
}

func TestLakeCoordinator(t *testing.T) {
	for _, loss := range []string{"approved", "verifying-image", "uploading", "waiting-upload", "creating", "accepted-before-response", "delayed-create-response", "waiting-create", "starting", "lost-start-response", "capturing-host-key", "verifying-guest"} {
		t.Run(loss, func(t *testing.T) {
			dir, device := t.TempDir(), t.TempDir()
			_, priv, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, "key"), priv, 0600); err != nil {
				t.Fatal(err)
			}
			pub, err := ssh.NewPublicKey(priv.Public())
			if err != nil {
				t.Fatal(err)
			}
			p := WorkloadPlan{Origin: "https://provider.example", Node: "node", Kind: "qemu", Controller: true,
				ImageURL:      "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
				ImageChecksum: strings.Repeat("a", 128), ImageStorage: "staging", VMID: 9913, Name: "trial", Storage: "disk", Zone: "zone", Bridge: "dev", Address: "192.0.2.21/24", Gateway: "192.0.2.1", Operator: "owner", PublicKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))), OperationID: strings.Repeat("a", 24), Boot: true}
			review, err := p.Review()
			if err != nil {
				t.Fatal(err)
			}
			const owner = "fixture-owner"
			j := lakeJournal{Plan: p, Approval: review.Digest, Owner: owner, History: []string{"approved"}}
			if err = j.save(dir); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewTLSServer(lakeDiscovery(dir))
			defer server.Close()
			discoverOn := func(client *http.Client, principal string, want int) lakeView {
				t.Helper()
				req, err := http.NewRequest("GET", server.URL, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer "+principal)
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				if resp.StatusCode != want {
					t.Fatal("unexpected discovery status", resp.StatusCode)
				}
				var view lakeView
				if want == 200 {
					decoder := json.NewDecoder(resp.Body)
					decoder.DisallowUnknownFields()
					if err := decoder.Decode(&view); err != nil {
						t.Fatal(err)
					}
				}
				return view
			}
			discover := func(principal string, want int) lakeView {
				t.Helper()
				return discoverOn(server.Client(), principal, want)
			}
			if err = os.WriteFile(filepath.Join(device, "session"), []byte(owner), 0600); err != nil {
				t.Fatal(err)
			}
			session, err := os.ReadFile(filepath.Join(device, "session"))
			if err != nil {
				t.Fatal(err)
			}
			initial := discover(string(session), 200)
			if initial.Phase != "approved" || initial.Revision != 1 {
				t.Fatal("missing initial approval")
			}
			lost := false
			discard := func(at string) {
				if at != loss {
					return
				}
				if err := os.RemoveAll(device); err != nil {
					t.Fatal(err)
				}
				server.Client().CloseIdleConnections()
				discover("helper", 403)
				view := discover(owner, 200)
				expected := at
				if at == "accepted-before-response" {
					expected = "creating"
				} else if at == "lost-start-response" {
					expected = "starting"
				}
				if view.Operation != initial.Operation || view.VM != p.VMID || view.Phase != expected {
					t.Fatal("replacement did not discover the same intent", view)
				}
				lost = true
			}
			discard("approved")
			f := &lakeProvider{t: t, dir: dir, review: review, loseResponse: loss == "accepted-before-response", onCreate: func() { discard("accepted-before-response") }}
			if loss == "lost-start-response" {
				f.onLostStart = func() { discard(loss) }
			}
			version := 1
			delayed := loss == "delayed-create-response"
			sawCreateTask := false
			progress := func(phase, task, key string) error {
				if delayed && phase == "waiting-create" && task != "" && task == f.task {
					sawCreateTask = true
				}
				if err := lakeAdvance(dir, owner, version, phase, task, key); err != nil {
					return err
				}
				version++
				discard(phase)
				return nil
			}
			// Hold the create response inside RoundTrip, after the provider has
			// accepted the request. A different device can reconcile while the
			// original worker is still waiting. No sleeps or concurrent writers.
			var committed []byte
			var phoneView lakeView
			var requestsAtHandoff int
			if delayed {
				f.onCreate = func() {
					laptop := discover(string(session), 200)
					if laptop.Phase != "creating" || laptop.Revision != version {
						t.Fatal("missing create intent")
					}
					server.Client().CloseIdleConnections()
					phone := &http.Client{Transport: server.Client().Transport.(*http.Transport).Clone()}
					defer phone.CloseIdleConnections()
					discoverOn(phone, "helper", 403)
					if discoverOn(phone, owner, 200) != laptop {
						t.Fatal("phone saw different intent")
					}
					if err := f.reconcile(owner); err != nil {
						t.Fatal(err)
					}
					phoneView = discoverOn(phone, owner, 200)
					if phoneView.Operation != laptop.Operation || phoneView.VM != laptop.VM || phoneView.Phase != "verifying-guest" || phoneView.Revision != version+3 {
						t.Fatal("phone did not advance the existing operation")
					}
					var readErr error
					committed, readErr = os.ReadFile(filepath.Join(dir, "journal"))
					if readErr != nil {
						t.Fatal(readErr)
					}
					requestsAtHandoff = f.requests
				}
			}
			downloads := 0
			run := func() error {
				return f.reader().runNativeVM(t.Context(), p, review.Digest, dir, progress, func(_ context.Context, _ WorkloadPlan, dir string) (*os.File, error) {
					downloads++
					return os.CreateTemp(dir, "image")
				}, func(context.Context, WorkloadPlan) (string, error) { return lakeHost, nil })
			}
			err = run()
			if !delayed && !lost {
				t.Fatal("checkpoint never reached", err)
			}
			switch {
			case delayed:
				if !sawCreateTask || !errors.Is(err, errLakeRefresh) || len(committed) == 0 {
					t.Fatal("late create response did not request a refresh", err)
				}
				if retry := run(); !errors.Is(retry, errLakeRefresh) {
					t.Fatal("stale laptop retry did not request a refresh", retry)
				}
				after, readErr := os.ReadFile(filepath.Join(dir, "journal"))
				if readErr != nil || !bytes.Equal(committed, after) || downloads != 1 || f.requests != requestsAtHandoff {
					t.Fatal("stale response or retry changed the journal or repeated provider work")
				}
				if discover(string(session), 200) != phoneView {
					t.Fatal("refreshed laptop did not converge on the phone's progress")
				}
				t.Log("Delayed create response and stale retry required refresh. Both devices now see one operation.")
			case f.onLostStart != nil:
				if err == nil || len(f.startReceipts) != 1 {
					t.Fatal("expected accepted start without acknowledgement")
				}
				before, err := os.ReadFile(filepath.Join(dir, "journal"))
				if err != nil {
					t.Fatal(err)
				}
				receipt := f.startReceipts[0]
				deny := func(principal string, evidence ...lakeStartReceipt) {
					t.Helper()
					f.startReceipts = evidence
					if f.reconcileStart(principal) == nil {
						t.Fatal("continued without verified start ownership")
					}
					after, err := os.ReadFile(filepath.Join(dir, "journal"))
					if err != nil || !bytes.Equal(before, after) {
						t.Fatal("uncertain start changed the checkpoint")
					}
				}
				deny("helper", receipt)
				deny(owner)
				deny(owner, receipt, receipt)
				deny(owner, lakeStartReceipt{"foreign", receipt.task})
				deny(owner, lakeStartReceipt{receipt.operation, strings.Replace(receipt.task, ":9913:", ":9914:", 1)})
				f.startStatusUnavailable = true
				deny(owner, receipt)
				f.startStatusUnavailable = false
				f.operation = "foreign"
				deny(owner, receipt)
				f.operation = p.OperationID
				f.startReceipts = []lakeStartReceipt{receipt}
				if err := f.reconcileStart(owner); err != nil {
					t.Fatal(err)
				}
				view := discover(owner, 200)
				if view.Phase != "verifying-guest" || view.Revision != version+1 || view.Operation != initial.Operation {
					t.Fatal("replacement did not recover the approved start")
				}
				requests := f.requests
				if f.reconcileStart(owner) == nil || !errors.Is(progress("capturing-host-key", receipt.task, ""), errLakeRefresh) ||
					!errors.Is(run(), errLakeRefresh) || requests != f.requests || downloads != 1 {
					t.Fatal("late start response or retry repeated provider work")
				}
			case f.loseResponse:
				if err == nil {
					t.Fatal("expected ambiguous create")
				}
				if f.reconcile("helper") == nil {
					t.Fatal("foreign owner resumed")
				}
				f.operation = "foreign"
				if f.reconcile(owner) == nil {
					t.Fatal("adopted unrelated resource")
				}
				f.operation = p.OperationID
				if err = f.reconcile(owner); err != nil {
					t.Fatal(err)
				}
				if err = progress("waiting-create", f.task, ""); !errors.Is(err, errLakeRefresh) {
					t.Fatal("late callback did not require refresh")
				}
				if f.reconcile(owner) == nil {
					t.Fatal("stale retry accepted")
				}
			case err != nil:
				t.Fatal(err)
			}
			got, err := readLake(dir)
			if err != nil || got.phase() != "verifying-guest" || got.HostKey != lakeHost || got.Task != lakeStart || discover(owner, 200).Revision != len(got.History) || got.Approval != review.Digest || f.upload != 1 || f.create != 1 || f.start != 1 {
				t.Fatalf("unexpected recovery %v, writes %d/%d/%d: %v", got.History, f.upload, f.create, f.start, err)
			}
			raw, err := os.ReadFile(filepath.Join(dir, "key"))
			if err != nil || len(raw) != ed25519.PrivateKeySize || !ed25519.PrivateKey(raw).Equal(priv) {
				t.Fatal("lost coordinator key")
			}
			t.Logf("VM %d, one upload/create/start, server history %v", got.Plan.VMID, got.History)
		})
	}
}
