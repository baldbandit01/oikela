package proxmox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

type rehearsalTransport func(*http.Request) (*http.Response, error)

func (f rehearsalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestCreateRehearsal(t *testing.T) {
	for _, scenario := range []struct {
		name             string
		rejectApproval   bool
		exitStatus       string
		actualBridge     string
		expectedRequests int
	}{
		{"verified", false, "OK", "srdev", 4},
		{"unapproved", true, "OK", "srdev", 0},
		{"provider failure", false, "error", "srdev", 2},
		{"wrong bridge", false, "OK", "srprod", 4},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			const task = "UPID:lab:synthetic"
			requests := make(chan string, 8)
			transport := rehearsalTransport(func(req *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				requests <- req.Method + " " + req.URL.Path
				var data any
				switch req.URL.Path {
				case "/api2/json/nodes/lab/qemu":
					if err := req.ParseForm(); err != nil {
						t.Error(err)
					}
					want := map[string][]string{
						"vmid": {"9913"}, "name": {"oikela-rehearsal-9913"}, "pool": {"lab"},
						"net0": {"virtio,bridge=srdev,firewall=1"}, "start": {"0"},
						"onboot": {"0"}, "cores": {"1"}, "memory": {"512"},
					}
					if !reflect.DeepEqual(map[string][]string(req.PostForm), want) ||
						req.Header.Get("Authorization") != "PVEAPIToken=lab@pve!writer=synthetic" {
						t.Error("unexpected create request")
					}
					data = task
				case "/api2/json/nodes/lab/tasks/" + task + "/status":
					data = map[string]string{"status": "stopped", "exitstatus": scenario.exitStatus}
				case "/api2/json/nodes/lab/qemu/9913/config":
					data = map[string]any{"name": "oikela-rehearsal-9913", "onboot": 0, "net0": "virtio=AA:BB:CC:DD:EE:FF,bridge=" + scenario.actualBridge + ",firewall=1"}
				case "/api2/json/nodes/lab/qemu/9913/status/current":
					data = map[string]string{"status": "stopped"}
				default:
					http.NotFound(w, req)
					return w.Result(), nil
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
				return w.Result(), nil
			})
			client := Reader{origin: "https://fixture.invalid", client: &http.Client{Transport: transport}, token: "lab@pve!writer=synthetic"}
			plan := RehearsalPlan{Origin: client.origin, Node: "lab", VMID: 9913, Pool: "lab", Bridge: "srdev"}
			_, digest, err := plan.Review()
			if err != nil {
				t.Fatal(err)
			}
			if scenario.rejectApproval {
				plan.Bridge = "srprod"
			}
			_, err = client.CreateRehearsal(context.Background(), plan, digest)
			if (err == nil) != (scenario.name == "verified") {
				t.Fatalf("unexpected result: %v", err)
			}
			want := []string{
				"POST /api2/json/nodes/lab/qemu",
				"GET /api2/json/nodes/lab/tasks/" + task + "/status",
				"GET /api2/json/nodes/lab/qemu/9913/config",
				"GET /api2/json/nodes/lab/qemu/9913/status/current",
			}[:scenario.expectedRequests]
			if len(requests) != len(want) {
				t.Fatalf("got %d requests, want %d", len(requests), len(want))
			}
			for _, expected := range want {
				if got := <-requests; got != expected {
					t.Fatalf("got %q, want %q", got, expected)
				}
			}
		})
	}
}
