//go:build linux

package managedhome

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCompletedPackageStageRequiresExistingFileJournal(t *testing.T) {
	plan, agent, _ := combinedPackageFixture(t)
	directory := filepath.Join(t.TempDir(), "missing")
	if _, err := observeCompletedPackageStageWithVerifiedOwner(context.Background(), plan, agent,
		&FileDurableOperationStore{Dir: directory}); err == nil {
		t.Fatal("missing journal was accepted")
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Fatal("read-only package status created a journal directory")
	}
	store := &FileDurableOperationStore{Dir: filepath.Join(t.TempDir(), "completed")}
	if err := ApplyDebianPackagePlan(context.Background(), plan, plan.Digest, agent, store); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(store.Dir, "operation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if status, err := observeCompletedPackageStageWithVerifiedOwner(context.Background(), plan, agent,
		&FileDurableOperationStore{Dir: store.Dir}); err != nil || !status.Completed {
		t.Fatalf("completed file journal could not be read: %+v, %v", status, err)
	}
	after, err := os.ReadFile(filepath.Join(store.Dir, "operation.json"))
	if err != nil || string(after) != string(before) {
		t.Fatal("read-only package status changed the journal")
	}
	if os.Geteuid() != 0 {
		beforeInstalls, beforeSimulations := agent.installs, agent.simulations
		if status, err := ObserveCompletedDebianPackageStage(context.Background(), plan, agent,
			&FileDurableOperationStore{Dir: store.Dir}); err == nil || status.Completed ||
			agent.installs != beforeInstalls || agent.simulations != beforeSimulations {
			t.Fatalf("unprivileged file journal was accepted or had effects: %+v, %v", status, err)
		}
		after, err := os.ReadFile(filepath.Join(store.Dir, "operation.json"))
		if err != nil || string(after) != string(before) {
			t.Fatal("unprivileged status changed the journal")
		}
	} else {
		if status, err := ObserveCompletedDebianPackageStage(context.Background(), plan, agent,
			&FileDurableOperationStore{Dir: store.Dir}); err != nil || !status.Completed {
			t.Fatalf("root-owned file journal was not accepted: %+v, %v", status, err)
		}
	}
	for _, tc := range []struct{ name, payload string }{
		{"duplicate phase", fmt.Sprintf(`{"Digest":%q,"Phase":"applying","Phase":"done","Allocation":""}`, plan.Digest)},
		{"case conflicting phase", fmt.Sprintf(`{"Digest":%q,"phase":"applying","Phase":"done","Allocation":""}`, plan.Digest)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(store.Dir, "operation.json")
			if err := os.WriteFile(path, []byte(tc.payload), 0600); err != nil {
				t.Fatal(err)
			}
			beforeInstalls, beforeSimulations := agent.installs, agent.simulations
			status, err := observeCompletedPackageStageWithVerifiedOwner(context.Background(), plan, agent,
				&FileDurableOperationStore{Dir: store.Dir})
			if err == nil || status.Completed || agent.installs != beforeInstalls || agent.simulations != beforeSimulations {
				t.Fatalf("ambiguous journal was accepted or had effects: %+v, %v", status, err)
			}
			after, err := os.ReadFile(path)
			if err != nil || string(after) != tc.payload {
				t.Fatal("status changed ambiguous journal")
			}
		})
	}
	if os.Geteuid() == 0 {
		path := filepath.Join(store.Dir, "operation.json")
		if err := os.WriteFile(path, before, 0600); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{store.Dir, filepath.Join(store.Dir, "operation.lock"), path} {
			if err := os.Chown(name, 65534, 65534); err != nil {
				t.Fatal(err)
			}
		}
		beforeInstalls, beforeSimulations := agent.installs, agent.simulations
		status, err := ObserveCompletedDebianPackageStage(context.Background(), plan, agent,
			&FileDurableOperationStore{Dir: store.Dir})
		if err == nil || status.Completed || agent.installs != beforeInstalls || agent.simulations != beforeSimulations {
			t.Fatalf("non-root-owned journal was accepted or had effects: %+v, %v", status, err)
		}
		after, err := os.ReadFile(path)
		if err != nil || string(after) != string(before) {
			t.Fatal("owner refusal changed the journal")
		}
	}
}
