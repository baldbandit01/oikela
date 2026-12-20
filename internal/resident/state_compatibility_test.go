package resident

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStateCompatibilityBeforeReconciliation(t *testing.T) {
	const valid = `{"schema":1,"mode":"version 1","managed":false,"operations":[{"id":"fixture","action":"create","status":"running","at":"2026-01-01T00:00:00Z","detail":""}]}`
	for name, raw := range map[string]string{
		"missing schema":          strings.Replace(valid, `"schema":1,`, "", 1),
		"missing mode":            strings.Replace(valid, `"mode":"version 1",`, "", 1),
		"missing management":      strings.Replace(valid, `"managed":false,`, "", 1),
		"null schema":             strings.Replace(valid, `"schema":1`, `"schema":null`, 1),
		"future schema":           strings.Replace(valid, `"schema":1`, `"schema":2`, 1),
		"conflicting versions":    strings.Replace(valid, `"schema":1`, `"schema":2,"schema":1`, 1),
		"case variant":            strings.Replace(valid, `"schema":1`, `"schema":2,"Schema":1`, 1),
		"unknown field":           strings.Replace(valid, `"schema":1`, `"schema":1,"future":true`, 1),
		"unknown operation field": strings.Replace(valid, `"id"`, `"future":true,"id"`, 1),
		"duplicate status":        strings.Replace(valid, `"status"`, `"status":"failed","status"`, 1),
		"trailing value":          valid + "{}",
		"null":                    "null",
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "controller")
			path := filepath.Join(dir, "state.json")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := atomicWrite(path, []byte(raw)); err != nil {
				t.Fatal(err)
			}
			if c, err := Open(dir); err == nil {
				c.Close()
				t.Error("incompatible state accepted")
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != raw {
				t.Fatal("state changed during failed open", err)
			}
			if err := atomicWrite(path, []byte(valid)); err != nil {
				t.Fatal(err)
			}
			c, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if ops := c.View().State.Operations; len(ops) != 1 || ops[0].Status != "interrupted" {
				t.Fatal("valid retry did not reconcile")
			}
		})
	}
}

// The second schema exists only in this rehearsal. The current reader must
// never reconcile or rewrite it, even when a binary health check fails.
func TestStateCompatibilityInterruptedUpgrade(t *testing.T) {
	for _, published := range []bool{false, true} {
		name := "before publication"
		if published {
			name = "after publication"
		}
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "controller")
			c, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			act(t, c, "create", "")
			if err := c.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "state.json")
			read := func(path string) []byte {
				t.Helper()
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			write := func(path string, b []byte) {
				t.Helper()
				if err := atomicWrite(path, b); err != nil {
					t.Fatal(err)
				}
			}
			original := read(path)
			backup := path + ".backup"
			write(backup, original)
			type futureState struct {
				State
				Generation string `json:"generation"`
			}
			var next futureState
			if err := json.Unmarshal(read(backup), &next); err != nil {
				t.Fatal(err)
			}
			next.Schema = 2
			next.Generation = "fixture-only"
			migrated, err := json.Marshal(next)
			if err != nil {
				t.Fatal(err)
			}
			active, candidate := filepath.Join(dir, "active"), filepath.Join(dir, "candidate")
			write(active, []byte("old"))
			write(candidate, []byte("new"))
			var restarted bool
			err = swapControllerBinary(active, candidate, func(version string) error {
				if version == "new" {
					if published {
						write(path, migrated)
					}
					return errors.New("simulated health failure")
				}
				restarted = true
				prior, err := Open(dir)
				if err == nil {
					prior.Close()
				}
				if (err == nil) == published {
					t.Fatal("wrong reader accepted after interruption", err)
				}
				return err
			}, "old", "new")
			if err == nil || !restarted || string(read(active)) != "old" {
				t.Fatal("missing rollback attempt", err)
			}
			if !bytes.Equal(read(backup), original) {
				t.Fatal("previous recovery point changed")
			}
			restoreDir := filepath.Join(dir, "isolated-restore")
			if err := os.Mkdir(restoreDir, 0700); err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(restoreDir, "state.json"), read(backup))
			restored, errRestore := Open(restoreDir)
			if errRestore != nil {
				t.Fatal(errRestore)
			}
			defer restored.Close()
			if state := restored.View().State; state.Schema != 1 || !state.Managed ||
				len(state.Operations) != 1 || state.Operations[0].ID != next.Operations[0].ID {
				t.Fatal("isolated restore did not retain the previous record")
			}
			if !published {
				if !bytes.Equal(read(path), original) {
					t.Fatal("previous live state changed")
				}
				return
			}
			if !strings.Contains(err.Error(), "needs attention") || !bytes.Equal(read(path), migrated) {
				t.Fatal("silent downgrade", err)
			}
			var recovered futureState
			if err := json.Unmarshal(read(path), &recovered); err != nil || !reflect.DeepEqual(recovered, next) {
				t.Fatal("forward reader lost state", err)
			}
		})
	}
}

// An interrupted swap may leave the original executable as the only
// rollback copy. A second update must not replace either file.
func TestStateCompatibilityPendingSwap(t *testing.T) {
	dir := t.TempDir()
	active, candidate := filepath.Join(dir, "active"), filepath.Join(dir, "candidate")
	files := map[string]string{active: "unverified", active + ".previous-update": "previous", candidate: "next"}
	for path, data := range files {
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := swapControllerBinary(active, candidate, func(string) error { t.Fatal("unexpected restart"); return nil }, "unverified", "next"); err == nil {
		t.Fatal("replaced a pending update")
	}
	for path, data := range files {
		if got, err := os.ReadFile(path); err != nil || string(got) != data {
			t.Fatal("lost pending update", err)
		}
	}
}
