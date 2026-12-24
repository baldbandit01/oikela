//go:build linux

package managedhome

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCompletedPackageStageRequiresExistingFileJournal(t *testing.T) {
	plan, agent, _ := combinedPackageFixture(t)
	directory := filepath.Join(t.TempDir(), "missing")
	if _, err := ObserveCompletedDebianPackageStage(context.Background(), plan, agent,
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
	if status, err := ObserveCompletedDebianPackageStage(context.Background(), plan, agent,
		&FileDurableOperationStore{Dir: store.Dir}); err != nil || !status.Completed {
		t.Fatalf("completed file journal could not be read: %+v, %v", status, err)
	}
	after, err := os.ReadFile(filepath.Join(store.Dir, "operation.json"))
	if err != nil || string(after) != string(before) {
		t.Fatal("read-only package status changed the journal")
	}
}
