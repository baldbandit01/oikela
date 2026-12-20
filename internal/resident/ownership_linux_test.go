package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"oikela/internal/backup"
)

// A deliberately small application and issuer for the restore experiment.
// Fixed credentials stand in for separately verified identities. No native
// Photos, real grant issuance or public trust is implied.
type accessSnapshot struct {
	Revision                  int
	Active, Shared            bool
	Original, Caption, Digest string
}

type photoFixture struct {
	server *httptest.Server
	state  atomic.Pointer[accessSnapshot]
}

func servePhotoFixture(t *testing.T, library string) *photoFixture {
	t.Helper()
	app := &photoFixture{}
	app.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := app.state.Load()
		if s == nil {
			http.Error(w, "offline", 503)
			return
		}
		credential := r.Header.Get("Authorization")
		owner := credential == "Bearer owner"
		member := credential == "Bearer member-session"
		switch r.URL.Path {
		case "/login":
			if owner || (s.Active && credential == "Bearer member-proof") {
				if !owner {
					w.Header().Set("X-Session", "member-session")
				}
				w.WriteHeader(204)
				return
			}
		case "/manage":
			if owner {
				w.WriteHeader(204)
				return
			}
		case "/original", "/share/old":
			if owner || (s.Active && s.Shared && (member || r.URL.Path == "/share/old")) {
				if !filepath.IsLocal(s.Original) {
					http.Error(w, "invalid catalog", 500)
					return
				}
				data, err := os.ReadFile(filepath.Join(library, s.Original))
				if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != s.Digest {
					http.Error(w, "media unavailable", 503)
					return
				}
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("X-Caption", s.Caption)
				w.Write(data)
				return
			}
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(app.server.Close)
	return app
}

func (a *photoFixture) request(t *testing.T, path, proof string, want int) []byte {
	t.Helper()
	req, err := http.NewRequest("GET", a.server.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if proof != "" {
		req.Header.Set("Authorization", "Bearer "+proof)
	}
	resp, err := a.server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != want || (want == 403 && len(data) != 0) {
		t.Fatalf("%s returned %d, wanted %d (%v)", path, resp.StatusCode, want, err)
	}
	if path == "/login" && want == 204 && proof == "member-proof" && resp.Header.Get("X-Session") != "member-session" {
		t.Fatal("session not issued")
	}
	if want == 200 && resp.Header.Get("X-Caption") != a.state.Load().Caption {
		t.Fatal("missing caption")
	}
	return data
}

type fixturePG func(string, ...string) []byte

// Load both databases independently. A missing or stale external checkpoint
// restricts member access even when the restored issuer still says active.
func (db fixturePG) load(t *testing.T, checkpoint int) *accessSnapshot {
	t.Helper()
	s := new(accessSnapshot)
	for name, query := range map[string]string{
		"identity": "SELECT row_to_json(m) FROM membership m",
		"photos":   "SELECT row_to_json(p) FROM photos p",
	} {
		if err := json.Unmarshal(db("psql", "-d", name, "-Atc", query), s); err != nil {
			t.Fatal(err)
		}
	}
	if checkpoint <= 0 || checkpoint != s.Revision {
		s.Active = false
	}
	return s
}

const fixturePassphrase = "fixture owner passphrase"

// Exercise the local sign-in and receipt routes, independent of the modeled
// household issuer. The exported receipt is the input to clean recovery.
func downloadRecoveryResponse(t *testing.T, p *providerControl, access *identityAccess, path string) *httptest.ResponseRecorder {
	t.Helper()
	const host = "127.0.0.1:18794"
	const origin = "http://" + host
	handler := handlerWithIdentity(access.controller, p, access, host, "", "fixture", "", nil)
	form := url.Values{"csrf": {"fixture"}, "password": {fixturePassphrase}}
	req := httptest.NewRequest(http.MethodPost, origin+"/auth/local", strings.NewReader(form.Encode()))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	login := httptest.NewRecorder()
	handler.ServeHTTP(login, req)
	if login.Code != http.StatusSeeOther || len(login.Result().Cookies()) != 1 {
		t.Fatal("independent sign-in failed")
	}
	req = httptest.NewRequest(http.MethodGet, origin+path, nil)
	req.AddCookie(login.Result().Cookies()[0])
	out := httptest.NewRecorder()
	handler.ServeHTTP(out, req)
	return out
}

func downloadPoint(t *testing.T, p *providerControl, access *identityAccess, h *householdProtection) backup.Receipt {
	t.Helper()
	out := downloadRecoveryResponse(t, p, access, "/home/protection/recovery-receipt")
	var point struct {
		backup.Receipt
		CaptureInterval captureWindow
		VerifiedAt      time.Time
	}
	if out.Code != http.StatusOK || json.Unmarshal(out.Body.Bytes(), &point) != nil ||
		point.Receipt != h.Receipt || !point.VerifiedAt.Equal(h.VerifiedAt) ||
		!point.CaptureInterval.Start.Equal(h.Window.Start) || !point.CaptureInterval.End.Equal(h.Window.End) {
		t.Fatal("owner receipt did not match the selected point")
	}
	return point.Receipt
}

// Keep the real scheduler, on-disk selection and archive round trip. Only
// the guest producer is replaced. Stage SQL on the test goroutine so a
// failed fixture command can stop the test without killing the worker.
func (db fixturePG) capture(t *testing.T, p *providerControl, access *identityAccess, client backup.Client, library string, wantSuccess bool) backup.Receipt {
	return db.captureAt(t, p, access, client, library, wantSuccess, sourcePlacement())
}

func (db fixturePG) captureAt(t *testing.T, p *providerControl, access *identityAccess, client backup.Client, library string, wantSuccess bool, placement fixturePlacement) backup.Receipt {
	t.Helper()
	start := time.Now().UTC()
	catalog := db.load(t, 0)
	if catalog.Original != "one.png" {
		t.Fatal("unexpected catalog path")
	}
	original, readErr := os.ReadFile(filepath.Join(library, catalog.Original))
	entries := map[string][]byte{
		"guest/library/one.png": original,
		"guest/archive-profile": []byte(string(coreWithPhotosArchive) + "\n"),
	}
	for _, name := range []string{"photos", "identity"} {
		entries["guest/"+name+".dump"] = db("pg_dump", "-d", name, "-Fc", "--no-owner", "--no-privileges")
	}
	fixture := photosFixture{start: start, entries: entries, placement: placement,
		mismatch: readErr != nil || fmt.Sprintf("%x", sha256.Sum256(original)) != catalog.Digest}
	return fixture.capture(t, p, access, client, wantSuccess)
}

type photosFixture struct {
	start     time.Time
	entries   map[string][]byte
	placement fixturePlacement
	mismatch  bool
	library   func(*tar.Writer) error
}

func (f photosFixture) capture(t *testing.T, p *providerControl, access *identityAccess, client backup.Client, wantSuccess bool) backup.Receipt {
	t.Helper()
	start, entries := f.start, f.entries
	const catalogMismatch = "original disagrees with the Photos catalog"
	for _, name := range []string{"compose.yaml", "compose.access.yaml", "photos-config.json", ".env", ".photos-admin.json", "oauth-ca.pem", "identity/compose.yaml", "identity/.env", "identity/routes.yaml", "identity/ca.pem", "identity/tls.pem", "identity/tls.key", "login-client.pat", "oikela-home-portal/operation", "oikela-home-portal/config.json", "oikela-home-portal/oikela", "oikela-home-portal.service"} {
		entries["guest/"+name] = []byte("inert fixture")
	}
	for name, data := range f.placement.records(t) {
		entries[name] = data
	}
	for _, name := range []string{householdCertificateFile, dnsCredentialsFile} {
		entries["controller/"+name] = []byte("inert fixture")
	}
	end := time.Now().UTC()
	before := p.view("", nil).State.HomeProtection
	err := p.scheduleBackup(access, true, time.Now, func(ctx context.Context, _ providerJob, _ homeBackupOperation, id, series, verifier string, profile householdArchiveProfile) (backup.Receipt, error) {
		if before != nil && before.CaptureID != "" && before.CaptureID != id {
			return backup.Receipt{}, fmt.Errorf("retry changed capture ID")
		}
		if profile != coreWithPhotosArchive {
			return backup.Receipt{}, fmt.Errorf("expected Photos coverage")
		}
		if f.mismatch {
			return backup.Receipt{}, fmt.Errorf("%s", catalogMismatch)
		}
		entries["guest/guest-capture"] = []byte(id + "\n")
		entries["capture-complete"] = []byte(id + "\n")
		entries["controller/recovery.sha256"] = []byte(verifier)
		return client.Capture(ctx, id, series, func(dst io.Writer) error {
			w := tar.NewWriter(dst)
			if err := w.WriteHeader(&tar.Header{Name: "guest/library", Typeflag: tar.TypeDir}); err != nil {
				return err
			}
			if f.library != nil {
				if err := f.library(w); err != nil {
					return err
				}
			}
			for name, value := range entries {
				if err := writeCaptureEntry(w, name, value); err != nil {
					return err
				}
			}
			if err := w.Close(); err != nil {
				return err
			}
			return p.recordWindow(id, captureWindow{Start: start, End: end})
		}, func(r io.Reader) error {
			return verifyHouseholdArchiveProfile(r, id, verifier, true, profile)
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	p.jobs.Wait()
	h := p.view("", nil).State.HomeProtection
	if !wantSuccess {
		if before == nil || h.Status != "interrupted" || h.Detail != catalogMismatch || h.CaptureID == "" ||
			h.Receipt != before.Receipt || h.Window != before.Window || !h.VerifiedAt.Equal(before.VerifiedAt) {
			t.Fatal("failed capture changed the selected point or lost retry intent")
		}
	} else {
		if h.Status != "verified" || !h.Window.known(h.VerifiedAt) || !h.Window.Start.Equal(start) || !h.Window.End.Equal(end) ||
			h.Receipt.SnapshotID == "" || (before != nil && h.Receipt.SnapshotID == before.Receipt.SnapshotID) {
			t.Fatalf("fresh point unavailable: %s", h.Detail)
		}
		t.Logf("captured %s to %s, verified %s", start, end, h.VerifiedAt)
	}
	return downloadPoint(t, p, access, h)
}

func TestRestoredMemberAccess(t *testing.T) {
	pg := os.Getenv("OIKELA_TEST_POSTGRES")
	if pg == "" {
		t.Skip("set OIKELA_TEST_POSTGRES to the PostgreSQL bin directory")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	lab := t.TempDir()
	binary, binding, _, _ := disposableRepository(t, ctx, lab)
	source := filepath.Join(lab, "source")
	library := filepath.Join(source, "library")
	if err := os.MkdirAll(library, 0700); err != nil {
		t.Fatal(err)
	}
	writer := func(dir string) backup.Client {
		c, err := backup.NewClient(binary, filepath.Join(dir, "writer"), binding)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	original := image.NewRGBA(image.Rect(0, 0, 2, 1))
	original.Set(0, 0, color.RGBA{1, 2, 3, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, original); err != nil {
		t.Fatal(err)
	}
	expected := sha256.Sum256(buf.Bytes())
	if err := os.WriteFile(filepath.Join(library, "one.png"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	// Simulate explicit re-enrollment from independently held material.
	// Never load the archived provider, DNS or OIDC settings.
	controller := func() (*providerControl, *identityAccess) {
		verifier, err := prepareRecoveryVerifier(fixturePassphrase)
		if err != nil {
			t.Fatal(err)
		}
		p, access := syntheticHome(t, true)
		if err := atomicWrite(filepath.Join(access.controller.dir, "recovery.sha256"), []byte(verifier)); err != nil {
			t.Fatal(err)
		}
		return p, access
	}
	resident, access := controller()
	// Held separately before loss, without a last-minute export.
	expectedHome := sourcePlacement().home
	call, stop := recoveryPostgres(t, ctx, pg, filepath.Join(source, "db"))
	db := fixturePG(call)
	db("createdb", "photos")
	db("createdb", "identity")
	db("psql", "-v", "ON_ERROR_STOP=1", "-d", "photos", "-c", fmt.Sprintf("CREATE TABLE photos(original text PRIMARY KEY, caption text, shared boolean, digest text NOT NULL); INSERT INTO photos VALUES ('one.png','first',true,'%x')", expected))
	db("psql", "-v", "ON_ERROR_STOP=1", "-d", "identity", "-c", `
		CREATE TABLE membership(revision integer PRIMARY KEY, active boolean NOT NULL);
		INSERT INTO membership VALUES (1,false);
		CREATE TABLE invitation(code text PRIMARY KEY, subject text, expires timestamptz);
		INSERT INTO invitation VALUES ('old','member',now()-interval '1 minute');
		CREATE FUNCTION accept_invite(proof text, person text) RETURNS boolean LANGUAGE sql AS $$
		  WITH used AS (
		    DELETE FROM invitation WHERE code=proof AND subject=person AND expires>now() RETURNING subject
		  ), accepted AS (
		    UPDATE membership SET active=true WHERE EXISTS(SELECT FROM used) RETURNING active
		  ) SELECT EXISTS(SELECT FROM accepted)
		$$;`)
	accept := func(query, want string) {
		t.Helper()
		if got := strings.TrimSpace(string(db("psql", "-v", "ON_ERROR_STOP=1", "-d", "identity", "-Atc", query))); got != want {
			t.Fatalf("invitation result %q, want %q", got, want)
		}
	}
	accept("SELECT accept_invite('old','member')", "f")
	db("psql", "-v", "ON_ERROR_STOP=1", "-d", "identity", "-c",
		"UPDATE invitation SET code='new',expires=now()+interval '1 hour'")
	accept("SELECT accept_invite('old','member')", "f")
	accept("SELECT accept_invite('new','other')", "f")
	accept("SELECT accept_invite('new','member')", "t")
	accept("SELECT accept_invite('new','member')", "f")
	app := servePhotoFixture(t, library)
	app.state.Store(db.load(t, 1))
	app.request(t, "/login", "member-proof", 204)
	for _, read := range []struct{ path, proof string }{{"/original", "member-session"}, {"/share/old", ""}} {
		if sha256.Sum256(app.request(t, read.path, read.proof, 200)) != expected {
			t.Fatal("wrong shared original")
		}
	}
	app.request(t, "/manage", "member-session", 403)
	app.request(t, "/manage", "owner", 204)
	app.request(t, "/original", "other-member", 403)
	app.request(t, "/original", "other-home", 403)
	first := writer(source)
	old := db.capture(t, resident, access, first, library, true)
	// Simulate missing media while the issuer and core remain available.
	if err := os.Rename(library, library+"-away"); err != nil {
		t.Fatal(err)
	}
	app.request(t, "/original", "member-session", 503)
	app.request(t, "/manage", "owner", 204)
	if _, err := os.Stat(library); !os.IsNotExist(err) {
		t.Fatal("unexpected fallback media directory")
	}
	if err := os.Rename(library+"-away", library); err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(app.request(t, "/original", "member-session", 200)) != expected {
		t.Fatal("member read did not recover")
	}
	// Revoke at the issuer first. A delayed application update must not
	// leave the old share accessible in the interim.
	db("psql", "-v", "ON_ERROR_STOP=1", "-d", "identity", "-c", "UPDATE membership SET active=false,revision=revision+1")
	const checkpoint = 2
	app.state.Store(db.load(t, checkpoint))
	denied := func(a *photoFixture) {
		t.Helper()
		for _, check := range []struct{ path, proof string }{{"/original", "member-session"}, {"/login", "member-proof"}, {"/share/old", ""}} {
			a.request(t, check.path, check.proof, 403)
			if sha256.Sum256(a.request(t, "/original", "owner", 200)) != expected {
				t.Fatal("owner read failed alongside denial")
			}
		}
	}
	denied(app)
	db("psql", "-v", "ON_ERROR_STOP=1", "-d", "photos", "-c", "UPDATE photos SET shared=false")
	removedAt := time.Now().UTC()
	if resident.state.HomeProtection.Window.Start.After(removedAt) {
		t.Fatal("prior receipt cannot cover removal")
	}
	// A directory at the right path is insufficient. Substitute different
	// bytes and prove service and capture both refuse this catalog mismatch.
	away := library + "-away"
	if err := os.Rename(library, away); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(library, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(library, "one.png"), []byte("different media"), 0600); err != nil {
		t.Fatal(err)
	}
	app.request(t, "/original", "owner", 503)
	app.request(t, "/manage", "owner", 204)
	db.capture(t, resident, access, first, library, false)
	pending := resident.state.HomeProtection.CaptureID
	resident = restartHome(t, resident)
	if h := resident.state.HomeProtection; h.Receipt != old || h.CaptureID != pending || h.Status != "interrupted" {
		t.Fatal("restart lost the pre-revocation receipt or pending retry")
	}
	if err := os.Rename(library, library+"-rejected"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(away, library); err != nil {
		t.Fatal(err)
	}
	denied(app)
	point := db.capture(t, resident, access, first, library, true)
	resident = restartHome(t, resident)
	h := resident.state.HomeProtection
	if h.Status != "verified" || !h.Window.known(h.VerifiedAt) || !h.Window.Start.After(removedAt) || point == old || downloadPoint(t, resident, access, h) != point {
		t.Fatal("replacement requires a persisted, independently downloaded post-removal receipt")
	}
	// Compare the authenticated ZIP with the independently saved post-removal receipt.
	tools := filepath.Join(resident.dir, "tools")
	if err := os.Mkdir(tools, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(binary, filepath.Join(tools, filepath.Base(binary))); err != nil {
		t.Fatal(err)
	}
	cache, point := extractRecoveryCopy(t, downloadRecoveryResponse(t, resident, access, copyURL), point, false)
	resident.cancel()
	if err := access.controller.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(resident.dir, filepath.Join(source, "controller")); err != nil {
		t.Fatal(err)
	}
	app.server.Close()
	stop()
	if err := os.Rename(source, source+"-offline"); err != nil {
		t.Fatal(err)
	}
	if resp, err := app.server.Client().Get(app.server.URL + "/original"); err == nil {
		resp.Body.Close()
		t.Fatal("source still answering")
	}

	// Model loss of the release publisher separately from loss of the
	// original site. The local Kopia server uses its own subprocess.
	lossAt := time.Now()
	previousTransport := http.DefaultTransport
	defer func() { http.DefaultTransport = previousTransport }()
	var downloads atomic.Int32
	http.DefaultTransport = releaseTransport(func(req *http.Request) (*http.Response, error) {
		downloads.Add(1)
		return nil, fmt.Errorf("publisher unavailable")
	})
	missing := filepath.Join(t.TempDir(), "unpublished")
	if err := RecoverHouseholdArchive(ctx, binding, point, missing, t.TempDir(), 8<<20); err == nil || downloads.Load() != 1 {
		t.Fatal("expected a blocked publisher request with no retained tool", err)
	}
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Fatal("failed restore published output")
	}

	restore := func(receipt backup.Receipt) (fixturePG, string, fixturePlacement, func()) {
		t.Helper()
		root := t.TempDir()
		dir := filepath.Join(root, "recovered")
		if err := RecoverHouseholdArchive(ctx, binding, receipt, dir, cache, 8<<20); err != nil {
			t.Fatal(err)
		}
		if downloads.Load() != 1 {
			t.Fatal("retained recovery needed an unexpected HTTP request")
		}
		password, err := os.ReadFile(filepath.Join(dir, "controller/recovery.sha256"))
		if err != nil || !matchesRecoveryPassword(string(password), fixturePassphrase) {
			t.Fatal("independent recovery failed")
		}
		site, err := inspectPlacement(filepath.Join(dir, "controller"), expectedHome)
		if err != nil {
			t.Fatal(err)
		}
		query, shutdown := recoveryPostgres(t, ctx, pg, filepath.Join(root, "db"))
		for _, name := range []string{"photos", "identity"} {
			query("createdb", name)
			query("pg_restore", "--exit-on-error", "-d", name, filepath.Join(dir, "guest", name+".dump"))
		}
		return query, filepath.Join(dir, "guest/library"), site, shutdown
	}
	replacement, media, recovered, shutdown := restore(point)
	rebound, err := recovered.rebind(replacementGrant())
	if err != nil {
		t.Fatal(err)
	}
	after := servePhotoFixture(t, media)
	state := replacement.load(t, checkpoint)
	if state.Revision != checkpoint || state.Active || state.Shared || state.Caption != "first" {
		t.Fatal("revocation or catalog missing")
	}
	after.state.Store(state)
	after.request(t, "/login", "owner", 204)
	denied(after)
	t.Logf("synthetic loss through owner read and denial checks including missing-tool attempt: %s", time.Since(lossAt))
	// No metadata sidecars, captions, permissions or links accompany this copy.
	exported := filepath.Join(t.TempDir(), "export.png")
	if err := os.WriteFile(exported, after.request(t, "/original", "owner", 200), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exported)
	if err != nil || sha256.Sum256(data) != expected {
		t.Fatal("export digest mismatch")
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil || decoded.Bounds() != original.Bounds() {
		t.Fatal("independent decode failed")
	}
	if sha256.Sum256(after.request(t, "/original", "owner", 200)) != expected {
		t.Fatal("export changed source")
	}
	change, err := secret()
	if err != nil {
		t.Fatal(err)
	}
	replacement("psql", "-v", "ON_ERROR_STOP=1", "-d", "photos", "-c", fmt.Sprintf("UPDATE photos SET caption='%s'", change))
	after.state.Store(replacement.load(t, checkpoint))
	denied(after)
	next, nextAccess := controller()
	fresh := replacement.captureAt(t, next, nextAccess, writer(t.TempDir()), media, true, rebound)
	after.server.Close()
	shutdown()
	check, finalMedia, verified, done := restore(fresh)
	if verified.grant.Target != rebound.grant.Target || verified.grant.Audit != rebound.grant.Audit || verified.grant.Workload != rebound.grant.Workload {
		t.Fatal("replacement point did not preserve fresh placement and grants")
	}
	if got := check.load(t, checkpoint); got.Caption != change || got.Revision != checkpoint || got.Active || got.Shared {
		t.Fatal("fresh point failed readback")
	}
	final := servePhotoFixture(t, finalMedia)
	final.state.Store(check.load(t, checkpoint))
	denied(final)
	final.server.Close()
	done()

	// Supplemental older-point drill with independent history missing.
	stale, staleMedia, historical, finish := restore(old)
	if historical.grant.Target != sourcePlacement().grant.Target {
		t.Fatal("prior point changed")
	}
	defer finish()
	if prior := stale.load(t, 1); !prior.Active || !prior.Shared {
		t.Fatal("older point did not contain active access")
	}
	restricted := servePhotoFixture(t, staleMedia)
	for _, history := range []int{0, checkpoint} {
		restricted.state.Store(stale.load(t, history))
		denied(restricted)
	}
}
