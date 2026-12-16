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
	Revision          int
	Active, Shared    bool
	Original, Caption string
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
				if err != nil {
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

func (db fixturePG) capture(t *testing.T, ctx context.Context, client backup.Client, id, verifier, library string) backup.Receipt {
	t.Helper()
	start := time.Now().UTC()
	original, err := os.ReadFile(filepath.Join(library, "one.png"))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string][]byte{
		"guest/library/one.png": original,
		"guest/archive-profile": []byte(string(coreWithPhotosArchive) + "\n"),
		"guest/guest-capture":   []byte(id + "\n"), "capture-complete": []byte(id + "\n"),
		"controller/recovery.sha256": []byte(verifier),
	}
	for _, name := range []string{"photos", "identity"} {
		entries["guest/"+name+".dump"] = db("pg_dump", "-d", name, "-Fc", "--no-owner", "--no-privileges")
	}
	for _, name := range []string{"compose.yaml", "compose.access.yaml", "photos-config.json", ".env", ".photos-admin.json", "oauth-ca.pem", "identity/compose.yaml", "identity/.env", "identity/routes.yaml", "identity/ca.pem", "identity/tls.pem", "identity/tls.key", "login-client.pat", "oikela-home-portal/operation", "oikela-home-portal/config.json", "oikela-home-portal/oikela", "oikela-home-portal.service"} {
		entries["guest/"+name] = []byte("inert fixture")
	}
	for _, name := range []string{providerStateFile, providerSecretsFile, oidcSettingsFile, householdCertificateFile, householdIdentityFile, dnsCredentialsFile} {
		entries["controller/"+name] = []byte("inert fixture")
	}
	end := time.Now().UTC()
	receipt, err := client.Capture(ctx, id, "", func(dst io.Writer) error {
		w := tar.NewWriter(dst)
		if err := w.WriteHeader(&tar.Header{Name: "guest/library", Typeflag: tar.TypeDir}); err != nil {
			return err
		}
		for name, value := range entries {
			if err := writeCaptureEntry(w, name, value); err != nil {
				return err
			}
		}
		return w.Close()
	}, func(r io.Reader) error {
		return verifyHouseholdArchiveProfile(r, id, verifier, true, coreWithPhotosArchive)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("point %s captured %s to %s, verified %s", id, start, end, time.Now().UTC())
	return receipt
}

func TestRestoredMemberAccess(t *testing.T) {
	pg := os.Getenv("OIKELA_TEST_POSTGRES")
	if pg == "" {
		t.Skip("set OIKELA_TEST_POSTGRES to the PostgreSQL bin directory")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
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
	verifier, err := prepareRecoveryVerifier("fixture owner passphrase")
	if err != nil {
		t.Fatal(err)
	}
	call, stop := recoveryPostgres(t, ctx, pg, filepath.Join(source, "db"))
	db := fixturePG(call)
	db("createdb", "photos")
	db("createdb", "identity")
	db("psql", "-v", "ON_ERROR_STOP=1", "-d", "photos", "-c", "CREATE TABLE photos(original text PRIMARY KEY, caption text, shared boolean); INSERT INTO photos VALUES ('one.png','first',true)")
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
	old := db.capture(t, ctx, first, strings.Repeat("a", 24), verifier, library)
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
	point := db.capture(t, ctx, first, strings.Repeat("b", 24), verifier, library)
	app.server.Close()
	stop()
	if err := os.Rename(source, source+"-offline"); err != nil {
		t.Fatal(err)
	}
	if resp, err := app.server.Client().Get(app.server.URL + "/original"); err == nil {
		resp.Body.Close()
		t.Fatal("source still answering")
	}

	restore := func(receipt backup.Receipt) (fixturePG, string, func()) {
		t.Helper()
		root := t.TempDir()
		dir := filepath.Join(root, "recovered")
		if err := RecoverHouseholdArchive(ctx, binding, receipt, dir, filepath.Dir(binary), 8<<20); err != nil {
			t.Fatal(err)
		}
		password, err := os.ReadFile(filepath.Join(dir, "controller/recovery.sha256"))
		if err != nil || !matchesRecoveryPassword(string(password), "fixture owner passphrase") {
			t.Fatal("independent recovery failed")
		}
		query, shutdown := recoveryPostgres(t, ctx, pg, filepath.Join(root, "db"))
		for _, name := range []string{"photos", "identity"} {
			query("createdb", name)
			query("pg_restore", "--exit-on-error", "-d", name, filepath.Join(dir, "guest", name+".dump"))
		}
		return query, filepath.Join(dir, "guest/library"), shutdown
	}
	replacement, media, shutdown := restore(point)
	after := servePhotoFixture(t, media)
	state := replacement.load(t, checkpoint)
	if state.Revision != checkpoint || state.Active || state.Shared || state.Caption != "first" {
		t.Fatal("revocation or catalog missing")
	}
	after.state.Store(state)
	after.request(t, "/login", "owner", 204)
	denied(after)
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
	fresh := replacement.capture(t, ctx, writer(t.TempDir()), strings.Repeat("c", 24), verifier, media)
	after.server.Close()
	shutdown()
	check, _, done := restore(fresh)
	if got := check.load(t, checkpoint); got.Caption != change || got.Revision != checkpoint || got.Active || got.Shared {
		t.Fatal("fresh point failed readback")
	}
	done()

	// Supplemental older-point drill with independent history missing.
	stale, staleMedia, finish := restore(old)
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
