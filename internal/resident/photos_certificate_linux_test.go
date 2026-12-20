package resident

import (
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

// The guest-side TLS and rollback probes are exercised separately in
// test_photos_certificate.py. Feed both exit results through the controller
// and recover the exact preceding core point after a controller restart.
func TestPhotosCertificateFailureKeepsCore(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	binary, binding, _, _ := disposableRepository(t, ctx, t.TempDir())
	client, err := backup.NewClient(binary, t.TempDir(), binding)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	const id = "123456789012345678901234"
	const password = "synthetic prior recovery"
	verifier, err := prepareRecoveryVerifier(password)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC()
	data := fixtureProfileArchive(t, id, verifier, "", string(coreOnlyArchive)+"\n", false, nil)
	receipt, err := client.Capture(ctx, id, "", func(w io.Writer) error { _, err := w.Write(data); return err }, func(r io.Reader) error { return verifyHouseholdArchiveProfile(r, id, verifier, true, coreOnlyArchive) })
	if err != nil {
		t.Fatal(err)
	}
	checked := time.Now().UTC()
	for _, tc := range []struct{ code, want string }{{"1", "resume Photos setup"}, {"75", "use recovery on your setup computer"}} {
		t.Run(tc.code, func(t *testing.T) {
			p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
			op := p.state.HomePreparation
			op.Receipt, op.BackupVerifiedAt, op.Window = receipt, checked, captureWindow{Start: start, End: checked}
			fault := exec.CommandContext(ctx, "sh", "-c", "exit "+tc.code).Run()
			detail := photosCertificateError(fmt.Errorf("fixture: %w", fault)).Error()
			if err := p.recordPhotos(homePhotosOperation{Status: "interrupted", Phase: "install", Review: photosReview(op), Detail: detail}, nil); err != nil {
				t.Fatal(err)
			}
			reopened, err := openProvider(p.dir)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.cancel()
			reopened.listenerHost = p.listenerHost
			h := reopened.state.selectedProtection()
			if h.Receipt != receipt || !h.VerifiedAt.Equal(checked) || reopened.state.verifiedScope(h) != coreOnlyArchive || !reopened.state.HomePreparation.complete() {
				t.Fatal("prior core point changed")
			}
			session := httptest.NewRecorder()
			if err := a.signInAs(session, "OIDC", link); err != nil {
				t.Fatal(err)
			}
			handler := handlerWithIdentity(a.controller, reopened, a, p.listenerHost, "", "csrf", "", nil)
			for path, want := range map[string]string{"/home/photos": tc.want, "/home/access": "Manage access", "/setup/welcome": "Setup complete"} {
				r := httptest.NewRequest("GET", "http://"+p.listenerHost+path, nil)
				r.AddCookie(session.Result().Cookies()[0])
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				if w.Code != 200 || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), receipt.SnapshotID) {
					t.Fatalf("incorrect response for %s (%d)", path, w.Code)
				}
			}
			dest := filepath.Join(t.TempDir(), "restored")
			if err := RecoverHouseholdArchive(ctx, binding, h.Receipt, dest, filepath.Dir(binary), 8<<20); err != nil {
				t.Fatal(err)
			}
			saved, err := os.ReadFile(filepath.Join(dest, "controller/recovery.sha256"))
			if err != nil || !matchesRecoveryPassword(string(saved), password) {
				t.Fatal("prior recovery password no longer works")
			}
			if _, err := os.Stat(filepath.Join(dest, "guest/library")); !os.IsNotExist(err) {
				t.Fatal("unexpected Photos coverage")
			}
		})
	}
}
