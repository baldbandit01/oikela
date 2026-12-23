//go:build linux

package managedhome

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileDebianPackageStorePersistsPrivately(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "operations")
	store := &FileDebianPackageStore{Dir: dir}
	unlock, err := store.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); !os.IsNotExist(err) {
		t.Fatalf("expected absent operation, got %v", err)
	}
	record := DebianPackageRecord{Digest: "reviewed", Phase: "applying"}
	if err := store.Save(record); err != nil {
		t.Fatal(err)
	}
	unlock()
	info, err := os.Stat(filepath.Join(dir, "operation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("record mode %o", info.Mode().Perm())
	}
	second := &FileDebianPackageStore{Dir: dir}
	unlock, err = second.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	loaded, err := second.Load()
	if err != nil || loaded != record {
		t.Fatalf("record not durable: %v, %v", loaded, err)
	}
}

func TestFileDebianPackageStoreRejectsExposedRecord(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "operations")
	store := &FileDebianPackageStore{Dir: dir}
	unlock, err := store.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := os.WriteFile(filepath.Join(dir, "operation.json"), []byte(`{"Digest":"x","Phase":"done"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "operation.json"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil {
		t.Fatal("exposed operation record was accepted")
	}
}

func TestFileOperationStorePersistsNetworkAllocation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "network")
	store := &FileDurableOperationStore{Dir: dir}
	unlock, err := store.Lock()
	if err != nil {
		t.Fatal(err)
	}
	record := DurableOperationRecord{Digest: "reviewed", Phase: "done", Allocation: "10.231.24.1/24"}
	if err := store.Save(record); err != nil {
		t.Fatal(err)
	}
	unlock()
	second := &FileDurableOperationStore{Dir: dir}
	unlock, err = second.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	loaded, err := second.Load()
	if err != nil || loaded != record {
		t.Fatalf("network allocation was not durable: %v, %v", loaded, err)
	}
}
