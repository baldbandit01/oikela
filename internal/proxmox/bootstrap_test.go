package proxmox

import (
	"context"
	"crypto/sha512"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", path))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestControllerBootstrap(t *testing.T) {
	ctx := context.Background()
	i, err := decode[Inventory](fixture(t, "inventory/examples/proxmox-controller.json"))
	if err != nil {
		t.Fatal(err)
	}
	imageBytes := []byte("synthetic image")
	i.ImageSHA512 = fmt.Sprintf("%x", sha512.Sum512(imageBytes))
	inventory, err := json.Marshal(i)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := fixture(t, "tests/fixtures/proxmox-snapshot.json")
	key := []byte("ssh-ed25519 AAAA fixture\n")
	keyCheck := func(_ context.Context, argv []string, stdin []byte) ([]byte, error) {
		if argv[0] != "ssh-keygen" || string(stdin) != string(key) {
			t.Fatalf("preview invoked an unexpected command: %v", argv)
		}
		return nil, nil
	}
	plan, err := Review(ctx, inventory, snapshot, key, strings.Repeat("a", 40), strings.Repeat("b", 64), keyCheck)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Commands[0][3:5], []string{"--name", "oikela-controller"}) {
		t.Fatalf("legacy inventory changed default name: %v", plan.Commands[0])
	}
	repeat, err := Review(ctx, inventory, snapshot, key, plan.Revision, plan.Release, keyCheck)
	if err != nil || repeat.Approval != plan.Approval {
		t.Fatalf("plan is not deterministic: %v", err)
	}
	changed, err := Review(ctx, inventory, snapshot, key, plan.Revision, strings.Repeat("c", 64), keyCheck)
	if err != nil || changed.Approval == plan.Approval {
		t.Fatalf("approval did not bind the release: %v", err)
	}

	image := filepath.Join(t.TempDir(), "image.qcow2")
	if err := os.WriteFile(image, imageBytes, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, approval, node, failure, wantError string
		want                                     []string
	}{
		{"success", plan.Approval, plan.Node, "", "", []string{"qemu-img info", "pvesh get", "qm create", "qm set", "qm set", "qm set", "qm disk", "qm status"}},
		{"stale approval", changed.Approval, plan.Node, "", "approval", nil},
		{"wrong node", plan.Approval, "another-node", "", "reviewed Proxmox node", nil},
		{"wrong image", plan.Approval, plan.Node, "digest", "SHA-512", nil},
		{"occupied ID", plan.Approval, plan.Node, "pvesh get", "live ID check failed", []string{"qemu-img info", "pvesh get"}},
		{"partial creation", plan.Approval, plan.Node, "qm set", "inspect VM 110", []string{"qemu-img info", "pvesh get", "qm create", "qm set"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			run := func(_ context.Context, args []string, _ []byte) ([]byte, error) {
				action := strings.Join(args[:2], " ")
				calls = append(calls, action)
				if action == tc.failure {
					return nil, errors.New("simulated failure")
				}
				switch action {
				case "qemu-img info":
					got, err := os.ReadFile(args[len(args)-1])
					if err != nil || string(got) != string(imageBytes) {
						t.Fatalf("image was not staged: %v", err)
					}
					return []byte(`{"format":"qcow2","virtual-size":3221225472}`), nil
				case "qm status":
					return []byte("status: stopped\n"), nil
				}
				return nil, nil
			}
			path := image
			if tc.failure == "digest" {
				path = filepath.Join(t.TempDir(), "different")
				if err := os.WriteFile(path, []byte("different"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := Apply(ctx, plan, tc.approval, tc.node, path, key, run)
			if (tc.wantError == "" && err != nil) || (tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError))) {
				t.Fatalf("unexpected apply result: %v", err)
			}
			if !slices.Equal(calls, tc.want) {
				t.Fatalf("calls = %v, want %v", calls, tc.want)
			}
		})
	}
}

func TestControllerName(t *testing.T) {
	ctx := context.Background()
	i, err := decode[Inventory](fixture(t, "inventory/examples/proxmox-controller.json"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := fixture(t, "tests/fixtures/proxmox-snapshot.json")
	key := []byte("ssh-ed25519 AAAA fixture\n")
	review := func(i Inventory) (Plan, error) {
		data, err := json.Marshal(i)
		if err != nil {
			t.Fatal(err)
		}
		return Review(ctx, data, snapshot, key, strings.Repeat("a", 40), strings.Repeat("b", 64),
			func(_ context.Context, argv []string, _ []byte) ([]byte, error) {
				if argv[0] != "ssh-keygen" {
					t.Fatalf("unexpected command: %v", argv)
				}
				return nil, nil
			})
	}
	baseline, err := review(i)
	if err != nil {
		t.Fatal(err)
	}
	name := "oikela-controller-dev"
	i.ControllerName = &name
	plan, err := review(i)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Commands[0][3:5], []string{"--name", name}) || plan.Approval == baseline.Approval || plan.Inventory == baseline.Inventory {
		t.Fatalf("name not bound to reviewed plan: %+v", plan)
	}
	for _, invalid := range []string{"", "Oikela", "-dev", "dev-", "dev.example", "dev name", strings.Repeat("a", 64)} {
		t.Run(invalid, func(t *testing.T) {
			i.ControllerName = &invalid
			if _, err := review(i); err == nil || !strings.Contains(err.Error(), "controller_name") {
				t.Fatalf("invalid name accepted: %q, %v", invalid, err)
			}
		})
	}
}

func TestPreflightBlocksConflicts(t *testing.T) {
	i, err := decode[Inventory](fixture(t, "inventory/examples/proxmox-controller.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		mutate   func(*Snapshot)
		expected string
	}{
		{func(s *Snapshot) { s.Addresses = append(s.Addresses, i.Guests["controller"].IP) }, "already allocated"},
		{func(s *Snapshot) { s.IDs = append(s.IDs, i.Guests["controller"].ID) }, "already allocated"},
		{func(s *Snapshot) { s.Memory = 0 }, "capacity"},
		{func(s *Snapshot) { s.Networks = append(s.Networks, "10.77.20.128/25") }, "overlaps"},
	} {
		s, err := decode[Snapshot](fixture(t, "tests/fixtures/proxmox-snapshot.json"))
		if err != nil {
			t.Fatal(err)
		}
		test.mutate(&s)
		if _, err := preflight(i, s); err == nil || !strings.Contains(err.Error(), test.expected) {
			t.Fatalf("want %q, got %v", test.expected, err)
		}
	}
}
