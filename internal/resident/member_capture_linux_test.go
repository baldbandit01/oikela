//go:build oikela_photos_demo && linux

package resident

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

func memberFixtureArchive(t *testing.T, id, verifier string, data []byte) []byte {
	t.Helper()
	extra := map[string]string{"guest/library/example.jpg": "original"}
	if data != nil {
		extra["controller/"+memberFile] = string(data)
	}
	return fixtureProfileArchive(t, id, verifier, "", string(coreWithPhotosArchive)+"\n", false, extra)
}

func saveFixtureMember(t *testing.T, dir string, record memberRecord) []byte {
	t.Helper()
	if err := record.save(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, memberFile))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestMemberCaptureEvidence(t *testing.T) {
	const id = "abcdef0123456789abcdef01"
	dir := t.TempDir()
	check := func() func([]byte) error {
		fn, err := memberEvidence(dir)
		if err != nil || fn == nil {
			t.Fatal("missing record check")
		}
		return fn
	}
	verify := func(fn func([]byte) error, data []byte, valid bool) {
		t.Helper()
		payload := memberFixtureArchive(t, id, "fixture", data)
		err := verifyCaptureRecords(bytes.NewReader(payload), id, "fixture", true, coreWithPhotosArchive, fn)
		if (valid && err != nil) || (!valid && !errors.Is(err, errInvalidHouseholdArchive)) {
			t.Fatalf("unexpected member evidence decision, want valid=%t", valid)
		}
	}
	empty := check()
	verify(empty, nil, true)
	m := memberRecord{Subject: "fixture-member", State: "active"}
	active := saveFixtureMember(t, dir, m)
	verify(empty, nil, false)
	before := check()
	m.State, m.Removed = "removed", time.Now().UTC()
	removed := saveFixtureMember(t, dir, m)
	verify(before, active, false)
	verify(before, removed, false)
	after := check()
	verify(after, nil, false)
	verify(after, active, false)
	verify(after, removed, true)
	if err := os.Remove(filepath.Join(dir, memberFile)); err != nil {
		t.Fatal(err)
	}
	verify(after, removed, false)
	verify(check(), removed, false)
}

func TestMemberRemovalKopiaReadback(t *testing.T) {
	ctx := t.Context()
	lab, source := t.TempDir(), t.TempDir()
	binary, binding, _, _ := disposableRepository(t, ctx, lab)
	client, err := backup.NewClient(binary, filepath.Join(lab, "worker"), binding)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	verifier, err := prepareRecoveryVerifier("synthetic owner recovery password")
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	capture := func(id string, data []byte) (backup.Receipt, error) {
		check, err := memberEvidence(source)
		if err != nil {
			t.Fatal(err)
		}
		payload := memberFixtureArchive(t, id, verifier, data)
		return client.Capture(ctx, id, "", func(w io.Writer) error {
			writes++
			_, err := w.Write(payload)
			return err
		}, func(r io.Reader) error {
			return verifyCaptureRecords(r, id, verifier, true, coreWithPhotosArchive, check)
		})
	}
	const oldID = "aaaaaaaaaaaaaaaaaaaaaaaa"
	m := memberRecord{State: "active", Subject: "fixture-member", Home: identityLink{Subject: "fixture-owner"}}
	active := saveFixtureMember(t, source, m)
	first, err := capture(oldID, active)
	if err != nil || first.SnapshotID == "" {
		t.Fatal("initial capture failed", err)
	}
	m.State, m.Removed = "removed", time.Now().UTC()
	removed := saveFixtureMember(t, source, m)
	// The repository already committed this ID. A retry must inspect its
	// actual bytes even though the producer would now supply a removed record.
	if stale, err := capture(oldID, removed); !errors.Is(err, errInvalidHouseholdArchive) || stale != (backup.Receipt{}) || writes != 1 {
		t.Fatal("old operation did not stop on prior access state", err)
	}
	fresh, err := capture(strings.Repeat("b", 24), removed)
	if err != nil || fresh.SnapshotID == first.SnapshotID || writes != 2 {
		t.Fatal("fresh post-removal capture failed", err)
	}
	client.Close()
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	cache, point := retainedRecoveryCopy(t, lab, fresh)
	dst := filepath.Join(t.TempDir(), "replacement")
	if err := RecoverHouseholdArchive(ctx, binding, point, dst, cache, 1<<20); err != nil {
		t.Fatal(err)
	}
	var got memberRecord
	if err := readPrivateJSON(filepath.Join(dst, "controller"), memberFile, &got); err != nil || got != m {
		t.Fatal("restored record did not preserve the exact removal")
	}
	if data, err := os.ReadFile(filepath.Join(dst, "guest/library/example.jpg")); err != nil || string(data) != "original" {
		t.Fatal("missing restored original")
	}
}
