package resident

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestPhotosWriteFailure(t *testing.T) {
	for _, stage := range []string{"install", "protect", "finish"} {
		t.Run(stage, func(t *testing.T) {
			p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
			p.ctx = t.Context()
			p.credentials = &providerCredentials{}
			p.state.Job = &providerJob{Status: "ready"}
			p.state.HomeBackup = &homeBackupOperation{Phase: "verified"}
			review := photosReview(p.state.HomePreparation)
			old := verifiedProtection(p.state.HomePreparation.Receipt, captureWindow{}, time.Now())
			p.state.HomeProtection = old
			if err := os.Mkdir(filepath.Join(p.dir, providerStateFile), 0700); err != nil {
				t.Fatal(err)
			}
			var err error
			switch stage {
			case "install":
				err = p.startHouseholdPhotos(review, "fixture", link)
				if p.state.HomePhotos != nil {
					t.Fatal("phantom installation")
				}
			case "protect":
				p.state.HomePhotos = &homePhotosOperation{Review: review, Status: "waiting", Phase: "owner"}
				err = p.protectOptionalPhotos(a, review)
				if op := p.state.HomePhotos; op.Status != "waiting" || op.Phase != "owner" || op.CaptureID != "" {
					t.Fatal("phantom protection check")
				}
			case "finish":
				p.state.HomePhotos = &homePhotosOperation{Review: review, Status: "running", Phase: "backup", CaptureID: "existing"}
				receipt := backup.Receipt{SnapshotID: "new"}
				err = p.recordPhotos(homePhotosOperation{Review: review, Status: "ready", Phase: "complete", Receipt: receipt}, verifiedProtection(receipt, captureWindow{}, time.Now()))
				if op := p.state.HomePhotos; op.Status != "interrupted" || op.CaptureID != "existing" || op.Receipt.SnapshotID != "" {
					t.Fatal("uncommitted completion")
				}
			}
			if err == nil || p.fatal == nil || p.running || p.state.HomeProtection != old || !p.state.HomePreparation.complete() {
				t.Fatal("expected failed write with intact core home and protection")
			}
			session := httptest.NewRecorder()
			if err := a.signInAs(session, "OIDC", link); err != nil {
				t.Fatal(err)
			}
			h := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
			for _, owner := range []bool{false, true} {
				req := httptest.NewRequest("GET", "http://"+p.listenerHost+"/home/photos", nil)
				if owner {
					req.AddCookie(session.Result().Cookies()[0])
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				body := w.Body.String()
				if !owner {
					if w.Code != 200 || strings.Contains(body, "save progress") || strings.Contains(body, "Private fixture") {
						t.Fatal("private status leaked")
					}
					continue
				}
				if w.Code != 503 || !strings.Contains(body, "save progress") || !strings.Contains(body, "Check again") || strings.Contains(body, "data-photos") || strings.Contains(body, "http-equiv=") || strings.Contains(body, "Open Photos") {
					t.Fatalf("unsafe reconcile page %d", w.Code)
				}
			}
		})
	}
}

func TestPhotosRestartRetainsCaptureAndPriorProtection(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "client"})
	op := homePhotosOperation{Status: "running", Phase: "backup", Review: photosReview(p.state.HomePreparation), CaptureID: "resume-this"}
	prior := verifiedProtection(p.state.HomePreparation.Receipt, captureWindow{}, time.Now())
	if err := p.recordPhotos(op, prior); err != nil {
		t.Fatal(err)
	}
	window := captureWindow{Start: time.Now().Add(-time.Minute), End: time.Now()}
	if err := p.recordWindow(op.CaptureID, window); err != nil {
		t.Fatal(err)
	}
	reopened, err := openProvider(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.cancel()
	var disk providerState
	if err := readPrivateJSON(p.dir, providerStateFile, &disk); err != nil {
		t.Fatal(err)
	}
	for _, state := range []providerState{disk, reopened.state} {
		saved := state.HomePhotos
		if saved == nil || saved.Status != "interrupted" || saved.Phase != "backup" || saved.CaptureID != op.CaptureID || !saved.Window.Start.Equal(window.Start) || !saved.Window.End.Equal(window.End) || state.HomeProtection.Receipt.SnapshotID != prior.Receipt.SnapshotID {
			t.Fatal("restart lost the capture or prior receipt")
		}
	}
	reopened.listenerHost = p.listenerHost
	session := httptest.NewRecorder()
	if err := a.signInAs(session, "OIDC", link); err != nil {
		t.Fatal(err)
	}
	h := handlerWithIdentity(a.controller, reopened, a, p.listenerHost, "", "csrf", "", nil)
	r := httptest.NewRequest("GET", "http://"+p.listenerHost+"/home/photos", nil)
	r.AddCookie(session.Result().Cookies()[0])
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "restarted") || !strings.Contains(body, `value="protect"`) || strings.Contains(body, `value="install"`) || strings.Contains(body, "http-equiv=") {
		t.Fatal("page diverged from interrupted protection record")
	}
}
