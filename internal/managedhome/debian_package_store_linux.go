//go:build linux

package managedhome

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// FileDurableOperationStore keeps one operation under a private, root-owned
// directory. The record survives loss of the calling workstation.
type FileDurableOperationStore struct {
	Dir  string
	lock *os.File
}

type FileDebianPackageStore = FileDurableOperationStore

func (store *FileDurableOperationStore) Lock() (func(), error) {
	if store.Dir == "" {
		return nil, fmt.Errorf("a private operation directory is required")
	}
	if err := os.MkdirAll(store.Dir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(store.Dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("operation directory is not private")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		return nil, fmt.Errorf("operation directory has unexpected ownership")
	}
	path := filepath.Join(store.Dir, "operation.lock")
	fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	store.lock = os.NewFile(uintptr(fd), path)
	if err := syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		store.lock.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = store.lock.Close()
		store.lock = nil
	}, nil
}

// LockExisting shares the writer's advisory lock without creating a directory
// or lock file. It is for reviews that must leave missing evidence untouched.
func (store *FileDurableOperationStore) LockExisting() (func(), error) {
	info, err := os.Lstat(store.Dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("existing private operation directory is required")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		return nil, fmt.Errorf("operation directory has unexpected ownership")
	}
	path := filepath.Join(store.Dir, "operation.lock")
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("existing operation lock is required: %w", err)
	}
	store.lock = os.NewFile(uintptr(fd), path)
	lockInfo, err := store.lock.Stat()
	if err != nil || !lockInfo.Mode().IsRegular() || lockInfo.Mode().Perm()&0077 != 0 {
		store.lock.Close()
		store.lock = nil
		return nil, fmt.Errorf("existing operation lock is not private")
	}
	if stat, ok := lockInfo.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		store.lock.Close()
		store.lock = nil
		return nil, fmt.Errorf("operation lock has unexpected ownership")
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX); err != nil {
		store.lock.Close()
		store.lock = nil
		return nil, err
	}
	return func() {
		_ = syscall.Flock(fd, syscall.LOCK_UN)
		_ = store.lock.Close()
		store.lock = nil
	}, nil
}

func (store *FileDurableOperationStore) Load() (DurableOperationRecord, error) {
	if store.lock == nil {
		return DurableOperationRecord{}, fmt.Errorf("operation is not locked")
	}
	path := filepath.Join(store.Dir, "operation.json")
	info, err := os.Lstat(path)
	if err != nil {
		return DebianPackageRecord{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return DurableOperationRecord{}, fmt.Errorf("operation record is not private")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		return DurableOperationRecord{}, fmt.Errorf("operation record has unexpected ownership")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return DebianPackageRecord{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var record DebianPackageRecord
	if err := decoder.Decode(&record); err != nil {
		return DebianPackageRecord{}, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return DurableOperationRecord{}, fmt.Errorf("operation record has extra data")
	}
	return record, nil
}

func (store *FileDurableOperationStore) Save(record DurableOperationRecord) error {
	if store.lock == nil {
		return fmt.Errorf("operation is not locked")
	}
	temporary, err := os.CreateTemp(store.Dir, ".operation-*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if err := temporary.Chmod(0600); err != nil {
		temporary.Close()
		return err
	}
	if err := json.NewEncoder(temporary).Encode(record); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporary.Name(), filepath.Join(store.Dir, "operation.json")); err != nil {
		return err
	}
	directory, err := os.Open(store.Dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
