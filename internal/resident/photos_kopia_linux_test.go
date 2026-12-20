package resident

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

// Feed the same guest/library tree as the combined capture, including
// empty directories and Immich's marker files. Only accept fixture data.
func replayLibrary(name string) func(*tar.Writer) error {
	return func(out *tar.Writer) error {
		file, err := os.Open(name)
		if err != nil {
			return err
		}
		defer file.Close()
		r := tar.NewReader(file)
		for {
			h, err := r.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if h.Typeflag == tar.TypeDir && h.Name == "./" {
				continue
			}
			rel := strings.TrimSuffix(strings.TrimPrefix(h.Name, "./"), "/")
			if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || rel == "." || (h.Typeflag != tar.TypeDir && h.Typeflag != tar.TypeReg) {
				return fmt.Errorf("invalid fixture library entry")
			}
			if err := out.WriteHeader(&tar.Header{Name: "guest/library/" + rel, Typeflag: h.Typeflag, Size: h.Size, Mode: h.Mode}); err != nil {
				return err
			}
			if _, err := io.Copy(out, r); err != nil {
				return err
			}
		}
	}
}

func TestPhotosKopiaReplay(t *testing.T) {
	if os.Getenv("OIKELA_TEST_PHOTOS_KOPIA") != "1" {
		t.Skip("opt in to the isolated Immich and Kopia drill")
	}
	pg := os.Getenv("OIKELA_TEST_POSTGRES")
	if pg == "" || os.Getenv("OIKELA_TEST_KOPIA") == "" {
		t.Fatal("set OIKELA_TEST_POSTGRES and OIKELA_TEST_KOPIA")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	dir := t.TempDir()
	script, err := filepath.Abs("../../tests/lab/photos-replay.py")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "python3", "-B", script, "--kopia")
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		input.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	events := bufio.NewScanner(output)
	expect := func(event string) {
		t.Helper()
		if !events.Scan() || events.Text() != event {
			t.Fatalf("Photos did not reach %s", event)
		}
		t.Log(event)
	}
	send := func(reply string) {
		t.Helper()
		if _, err := fmt.Fprintln(input, reply); err != nil {
			t.Fatal(err)
		}
	}
	var prior backup.Receipt
	var priorVerified time.Time
	var binary string
	var binding backup.Binding
	var restart func() func()
	var stop func()
	placement := sourcePlacement()
	destination := filepath.Join(dir, "recovered")
	for round, event := range []string{"removed", "renamed"} {
		expect(event)
		if round == 1 {
			// Open the exported original outside Immich using a separate decoder.
			exported, err := os.ReadFile(filepath.Join(dir, "export.png"))
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(exported)) != "a0dc5c07d1b7a934a1654f8f6270485e3df9cf75c9d3269c2588910272b3a324" {
				t.Fatal("original export digest mismatch")
			}
			img, err := png.Decode(bytes.NewReader(exported))
			if err != nil || img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
				t.Fatal("exported PNG did not open")
			}
		}
		start := time.Now().UTC()
		send("capture")
		expect("staged")
		// Only Photos is native here. Use the existing synthetic home and an
		// independent test database in place of a household issuer.
		if round == 0 {
			binary, binding, restart, stop = disposableRepository(t, ctx, t.TempDir())
		}
		client, err := backup.NewClient(binary, filepath.Join(dir, "writer"), binding)
		if err != nil {
			t.Fatal(err)
		}
		p, access := syntheticHome(t, true)
		verifier, err := prepareRecoveryVerifier(fixturePassphrase)
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWrite(filepath.Join(access.controller.dir, "recovery.sha256"), []byte(verifier)); err != nil {
			t.Fatal(err)
		}
		capture := filepath.Join(dir, "capture")
		dump, err := os.ReadFile(filepath.Join(capture, "photos.dump"))
		if err != nil {
			t.Fatal(err)
		}
		db, finish := recoveryPostgres(t, ctx, pg, filepath.Join(capture, "pg"))
		db("createdb", "identity")
		if round == 0 {
			db("psql", "-d", "identity", "-v", "ON_ERROR_STOP=1", "-c",
				"CREATE TABLE fixture_owner (name text PRIMARY KEY); INSERT INTO fixture_owner VALUES ('test')")
		} else {
			db("pg_restore", "--exit-on-error", "-d", "identity", filepath.Join(destination, "guest", "identity.dump"))
			if err := os.RemoveAll(destination); err != nil {
				t.Fatal(err)
			}
		}
		identity := db("pg_dump", "-d", "identity", "-Fc", "--no-owner", "--no-privileges")
		finish()
		fixture := photosFixture{start: start, placement: placement, library: replayLibrary(filepath.Join(capture, "library.tar")),
			entries: map[string][]byte{"guest/photos.dump": dump, "guest/identity.dump": identity, "guest/archive-profile": []byte(string(coreWithPhotosArchive) + "\n")}}
		point := fixture.capture(t, p, access, client, true)
		if err := client.Close(); err != nil {
			t.Fatal(err)
		}
		p = restartHome(t, p)
		if downloadPoint(t, p, access, p.state.HomeProtection) != point {
			t.Fatal("controller lost the selected receipt")
		}
		tools := filepath.Join(p.dir, "tools")
		if err := os.Mkdir(tools, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(binary, filepath.Join(tools, filepath.Base(binary))); err != nil {
			t.Fatal(err)
		}
		h := p.state.HomeProtection
		if round == 1 && (point.SnapshotID == prior.SnapshotID || point.SHA256 == prior.SHA256 || !h.Window.Start.After(priorVerified)) {
			t.Fatal("replacement did not produce a fresh capture")
		}
		priorSource := prior
		prior, priorVerified = point, h.VerifiedAt
		cache, point := extractRecoveryCopy(t, downloadRecoveryResponse(t, p, access, copyURL), point, false)
		p.cancel()
		if err := access.controller.Close(); err != nil {
			t.Fatal(err)
		}
		send("saved")
		expect("offline")
		stop()
		for _, name := range []string{capture, filepath.Join(dir, "writer"), p.dir} {
			if err := os.RemoveAll(name); err != nil {
				t.Fatal(err)
			}
		}
		stop = restart()
		recoverPoint := func(receipt backup.Receipt) error {
			return RecoverHouseholdArchive(ctx, binding, receipt, destination, cache, 64<<20)
		}
		if round == 1 {
			if err := recoverPoint(backup.Receipt{SnapshotID: priorSource.SnapshotID, SHA256: point.SHA256}); err == nil || !strings.Contains(err.Error(), "did not match") {
				t.Fatal("old snapshot accepted with replacement digest", err)
			}
		}
		wrong := point
		wrong.SHA256 = strings.Repeat("0", 64)
		if err := recoverPoint(wrong); err == nil || !strings.Contains(err.Error(), "did not match") {
			t.Fatal("changed receipt did not fail digest verification", err)
		}
		if _, err := os.Lstat(destination); !os.IsNotExist(err) {
			t.Fatal("failed recovery published output")
		}
		if err := recoverPoint(point); err != nil {
			t.Fatal(err)
		}
		site, err := inspectPlacement(filepath.Join(destination, "controller"), placement.home)
		if err != nil || site.grant.Target != placement.grant.Target || site.grant.Audit != placement.grant.Audit || site.grant.Workload != placement.grant.Workload {
			t.Fatal("wrong placement in recovered backup", err)
		}
		if round == 0 {
			placement, err = site.rebind(replacementGrant())
			if err != nil {
				t.Fatal(err)
			}
		}
		dbDir := filepath.Join(dir, "replacement-pg")
		restored, closeDB := recoveryPostgres(t, ctx, pg, dbDir)
		restored("createdb", "identity")
		restored("pg_restore", "--exit-on-error", "-d", "identity", filepath.Join(destination, "guest", "identity.dump"))
		if got := restored("psql", "-d", "identity", "-Atc", "SELECT name FROM fixture_owner"); string(got) != "test\n" {
			t.Fatal("synthetic identity record did not survive")
		}
		closeDB()
		if err := os.RemoveAll(dbDir); err != nil {
			t.Fatal(err)
		}
		send("recovered")
	}
	expect("Restored owner, album, metadata, original and migration history matched")
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
