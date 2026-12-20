package proxmox

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func syntheticWorkloadPlan(kind string) WorkloadPlan {
	p := WorkloadPlan{Origin: "https://fixture.invalid", Node: "lab", Kind: kind, ImageURL: "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
		ImageChecksum: strings.Repeat("a", 128), ImageStorage: "local", Address: "10.77.30.21/24", Gateway: "10.77.30.1", Operator: "owner", PublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm+cEO35wC/kv1bBm", Boot: true, VMID: 9913, Name: "oikela-test", Storage: "local-zfs", Zone: "srzone", Bridge: "srdev"}
	if kind == "lxc" {
		p.Operator = "root"
		p.Nesting = true
		p.ImageURL = "https://download.proxmox.com/images/system/debian-13-standard_13.6-1_amd64.tar.zst"
	}
	return p
}

func TestProvisionWorkload(t *testing.T) {
	for _, kind := range []string{"qemu", "lxc"} {
		modes := []string{"success", "verify stopped", "recover stopped", "recover running", "dynamic network", "bad memory", "bad network", "bad storage", "denied", "validation errors", "wrong approval", "changed checksum", "lost create response", "lost boot response"}
		if kind == "lxc" {
			modes = append(modes, "missing nesting", "extra feature", "changed nesting")
		}
		for _, mode := range modes {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				p := syntheticWorkloadPlan(kind)
				review, err := p.Review()
				if err != nil {
					t.Fatal(err)
				}
				if kind == "lxc" && review.Create.Get("features") != "nesting=1" {
					t.Fatal("LXC create form must enable nesting")
				}
				if kind == "qemu" {
					want := "ssh-ed25519%20AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm%2BcEO35wC%2Fkv1bBm"
					if got := review.Create.Get("sshkeys"); got != want {
						t.Fatalf("sshkeys form field = %q, want %q", got, want)
					}
				}
				posts := 0
				booted := mode == "recover running"
				base := "/api2/json/nodes/lab/" + kind
				transport := rehearsalTransport(func(req *http.Request) (*http.Response, error) {
					w := httptest.NewRecorder()
					var data any
					config := map[string]any{"net0": "bridge=srdev,firewall=1,ip=" + p.Address + ",gw=" + p.Gateway, "ipconfig0": "ip=" + p.Address + ",gw=" + p.Gateway, "unprivileged": 1, "onboot": 0}
					switch req.URL.Path {
					case base:
						posts++
						if err := req.ParseForm(); err != nil || req.PostForm.Encode() != review.Create.Encode() {
							t.Error("wrong create form")
						}
						if mode == "denied" {
							w.WriteHeader(http.StatusForbidden)
							return w.Result(), nil
						}
						if mode == "validation errors" {
							w.WriteHeader(http.StatusBadRequest)
							_, _ = io.WriteString(w, `{"errors":{"memory":"provider diagnostic","unexpected":"secret data"}}`)
							return w.Result(), nil
						}
						if mode == "lost create response" {
							return nil, io.ErrUnexpectedEOF
						}
						data = "UPID:lab:create"
					case "/api2/json/nodes/lab/tasks/UPID:lab:create/status":
						data = map[string]string{"status": "stopped", "exitstatus": "OK"}
					case base + "/9913/config":
						if mode == "dynamic network" {
							config["ipconfig0"] = "ip=dhcp,ip=" + p.Address + ",gw=" + p.Gateway
							config["net0"] = "bridge=srdev,firewall=1,ip=dhcp,ip=" + p.Address + ",gw=" + p.Gateway
						}
						config["cores"] = 2
						config["memory"] = 2048
						if kind == "qemu" {
							config["memory"] = "2048"
						}
						if mode == "bad memory" {
							config["memory"] = 1024
						}
						config["ciuser"] = p.Operator
						config["boot"] = "order=scsi0"
						config["serial0"] = "socket"
						config["citype"] = "nocloud"
						config["sshkeys"] = p.PublicKey
						config["name"] = p.Name
						config["hostname"] = p.Name
						if mode == "bad network" {
							config["net0"] = "bridge=srprod,firewall=1"
						}
						disk := "scsi0"
						if kind == "qemu" {
							config["ide2"] = "local-zfs:vm-9913-cloudinit,media=cdrom"
						}
						if kind == "lxc" {
							disk = "rootfs"
							if mode != "missing nesting" {
								config["features"] = "nesting=1"
							}
							if mode == "extra feature" {
								config["features"] = "keyctl=1,nesting=1"
							}
						}
						config[disk] = "local-zfs:vm-9913-disk-0,size=8G"
						if mode == "bad storage" {
							config[disk] = "other:vm-9913-disk-0"
						}
						data = config
					case base + "/9913/status/current":
						state := "stopped"
						if booted {
							state = "running"
						}
						data = map[string]string{"status": state}
					case base + "/9913/status/start":
						if booted {
							t.Error("unexpected boot replay")
						}
						booted = true
						if mode == "lost boot response" {
							return nil, io.ErrUnexpectedEOF
						}
						data = "UPID:lab:boot"
					case "/api2/json/nodes/lab/tasks/UPID:lab:boot/status":
						data = map[string]string{"status": "stopped", "exitstatus": "OK"}
					default:
						t.Errorf("unexpected path %s", req.URL.Path)
						w.WriteHeader(404)
						return w.Result(), nil
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
					return w.Result(), nil
				})
				client := Reader{origin: p.Origin, client: &http.Client{Transport: transport}, token: "synthetic"}
				approval := review.Digest
				if mode == "wrong approval" {
					approval = "wrong"
				}
				if mode == "changed checksum" {
					p.ImageChecksum = p.ImageChecksum[:127] + "b"
				}
				if mode == "changed nesting" {
					p.Nesting = false
				}
				var task string
				switch mode {
				case "verify stopped":
					err = client.VerifyStoppedWorkload(context.Background(), p, approval)
				case "recover stopped":
					task, err = client.StartStoppedWorkload(context.Background(), p, approval)
				case "recover running":
					err = client.VerifyRunningWorkload(context.Background(), p, approval)
				default:
					task, err = client.ProvisionWorkload(context.Background(), p, approval)
				}
				if (err == nil) != (mode == "success" || mode == "verify stopped" || mode == "recover stopped" || mode == "recover running") {
					t.Fatalf("unexpected result %v", err)
				}
				want := 1
				if mode == "wrong approval" || mode == "changed checksum" || mode == "changed nesting" || mode == "verify stopped" || mode == "recover stopped" || mode == "recover running" {
					want = 0
				}
				if mode == "lost create response" && (task != "" || !strings.Contains(err.Error(), "inspect target and provider tasks")) {
					t.Fatalf("lost create response did not preserve recovery guidance: %q, %v", task, err)
				}
				if mode == "validation errors" && (task != "" || !strings.HasSuffix(err.Error(), "rejected fields: memory")) {
					t.Fatalf("expected only the rejected submitted field: %q, %v", task, err)
				}
				if mode == "lost boot response" && (task != "UPID:lab:create" || !strings.Contains(err.Error(), "inspect target")) {
					t.Fatalf("lost boot response did not preserve recovery guidance: %q, %v", task, err)
				}
				if booted != (mode == "success" || mode == "lost boot response" || mode == "recover stopped" || mode == "recover running") {
					t.Fatal("unexpected boot")
				}
				if posts != want {
					t.Fatalf("posts=%d want %d", posts, want)
				}
			})
		}
	}
}
