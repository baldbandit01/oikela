package proxmox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func preparedVMStores() []NodeStorage {
	return []NodeStorage{
		{ID: "disk", Type: "lvmthin", Content: "images", Enabled: true, Active: true, Available: 4 << 30},
		{ID: "staging", Type: "dir", Content: "import", Enabled: true, Active: true, Available: 1 << 30},
	}
}

func TestNativeVMStorageChanged(t *testing.T) {
	for _, tc := range []struct {
		name    string
		uploads int
		want    string
	}{
		{"unknown volume", 0, "setup file"},
		{"existing import", 0, "already exists"},
		{"offline", 0, "system storage"},
		{"full", 0, "setup files"},
		{"mixed", 0, "setup files"},
		{"duplicate", 0, "system storage"},
		{"larger image", 0, "setup files"},
		{"new backend", 1, "storage type"},
		{"lost disk", 1, "system storage"},
		{"changed purpose", 1, "setup files"},
		{"missing upload", 1, "setup file"},
		{"ambiguous upload", 1, "setup file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := WorkloadPlan{Origin: "https://provider.example", Node: "node", Kind: "qemu", ImageURL: "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2", ImageChecksum: strings.Repeat("a", 128), ImageStorage: "staging", VMID: 9913, Name: "trial", Storage: "disk", Zone: "zone", Bridge: "dev", Address: "192.0.2.21/24", Gateway: "192.0.2.1", Operator: "owner", PublicKey: lakeHost, OperationID: strings.Repeat("a", 24), Boot: true}
			review, err := p.Review()
			if err != nil {
				t.Fatal(err)
			}
			uploads := 0
			r := &Reader{origin: p.Origin, token: rTokenFixture, client: &http.Client{Transport: rehearsalTransport(func(req *http.Request) (*http.Response, error) {
				var data any
				switch req.Method + " " + req.URL.Path {
				case "GET /api2/json/nodes/node/storage":
					stores := preparedVMStores()
					switch tc.name {
					case "offline":
						stores[0].Active = false
					case "full":
						stores[1].Available--
					case "mixed":
						stores[1].Content = "iso,import"
					case "duplicate":
						stores = append(stores, stores[0])
					case "new backend":
						if uploads > 0 {
							stores[1].Type = "nfs"
						}
					case "lost disk":
						if uploads > 0 {
							stores[0].Available--
						}
					case "changed purpose":
						if uploads > 0 {
							stores[1].Content = "backup"
						}
					}
					data = stores
				case "GET /api2/json/nodes/node/storage/staging/content":
					volumes := []map[string]string{}
					if tc.name == "unknown volume" {
						volumes = append(volumes, map[string]string{})
					}
					if tc.name == "existing import" {
						volumes = append(volumes, map[string]string{"volid": review.ImageVolume})
					}
					if uploads > 0 && tc.name != "missing upload" {
						volumes = append(volumes, map[string]string{"volid": review.ImageVolume})
						if tc.name == "ambiguous upload" {
							volumes = append(volumes, volumes[0])
						}
					}
					data = volumes
				case "POST /api2/json/nodes/node/storage/staging/upload":
					uploads++
					data = "UPID:node:upload"
				case "GET /api2/json/nodes/node/tasks/UPID:node:upload/status":
					data = map[string]string{"status": "stopped", "exitstatus": "OK"}
				default:
					t.Fatalf("unexpected effect or request %s %s", req.Method, req.URL.Path)
				}
				w := httptest.NewRecorder()
				if err := json.NewEncoder(w).Encode(map[string]any{"data": data}); err != nil {
					t.Fatal(err)
				}
				return w.Result(), nil
			})}}
			err = r.runNativeVM(t.Context(), p, review.Digest, t.TempDir(), func(phase, task, key string) error {
				if phase == "creating" {
					t.Fatal("creation or network activation reached with stale storage")
				}
				return nil
			}, func(_ context.Context, _ WorkloadPlan, dir string) (*os.File, error) {
				f, err := os.CreateTemp(dir, "image")
				if err != nil {
					return nil, err
				}
				size := int64(1)
				if tc.name == "larger image" {
					size = 1<<30 + 1
				}
				if err := f.Truncate(size); err != nil {
					f.Close()
					return nil, err
				}
				return f, nil
			}, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) || uploads != tc.uploads {
				t.Fatalf("uploads=%d, error=%v", uploads, err)
			}
		})
	}
}
