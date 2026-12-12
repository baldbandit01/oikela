package resident

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/proxmox"
)

func TestProviderOnboardingRequiresAuthenticationAndReviewedStorage(t *testing.T) {
	c := openFixture(t, filepath.Join(t.TempDir(), "state"))
	defer c.Close()
	provider, err := openProvider(c.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer provider.cancel()
	var stores []proxmox.NodeStorage
	if err := json.Unmarshal([]byte(`[{"storage":"images","type":"dir","content":"import,vztmpl","active":1,"enabled":1,"avail":4294967296}]`), &stores); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("local-admin"))
	handler := handlerWithProvider(c, provider, "localhost", hex.EncodeToString(digest[:]), "fixture", "", nil)
	request := func(method string, values url.Values, authentication bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://localhost/proxmox", strings.NewReader(values.Encode()))
		req.Header.Set("Origin", "http://localhost")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if authentication {
			req.SetBasicAuth("admin", "local-admin")
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	if response := request("GET", nil, false); response.Code != http.StatusUnauthorized {
		t.Fatal("provider onboarding is accessible without admin authentication")
	}
	if response := request("GET", nil, true); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `value="create" checked`) {
		t.Fatalf("expected automatic enrollment to be the default: %s", response.Body.String())
	}
	var iso []proxmox.NodeStorage
	if err := json.Unmarshal([]byte(`[{"storage":"iso-library","content":"iso","active":1,"enabled":1,"avail":8589934592}]`), &iso); err != nil {
		t.Fatal(err)
	}
	provider.draft = &providerDraft{ID: "draft", Target: proxmox.EnrollmentTarget{Origin: "https://provider.example",
		Node: "node", VMID: 9913, DiskStorage: "disk", Zone: "zone", Bridge: "dev"}, Create: true,
		Stores: stores, ISOs: iso, audit: "credential-must-not-render"}
	selectForm := url.Values{"draft": {"draft"}, "action": {"select-staging"}, "image_storage": {"images"}, "iso_storage": {"iso-library"}}
	if response := request("POST", selectForm, true); response.Code != http.StatusForbidden {
		t.Fatal("provider action accepted without CSRF token")
	}
	selectForm.Set("csrf", "fixture")
	if response := request("POST", selectForm, true); response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/proxmox/setup/review" {
		t.Fatalf("selection failed: %s", response.Body.String())
	}
	web := request("GET", nil, true).Body.String()
	if !strings.Contains(web, "Datastore.AllocateTemplate") || !strings.Contains(web, "/storage/images") ||
		!strings.Contains(web, "iso-library") || strings.Contains(web, "/storage/iso-library") ||
		provider.draft.Target.ISOStorage != "iso-library" || strings.Contains(web, "credential-must-not-render") {
		t.Fatal("storage review must show effective scope without credential secrets")
	}
	auditHeading, workloadHeading := strings.Index(web, ">Read only</h3>"), strings.Index(web, ">Workload</h3>")
	if auditHeading < 0 || workloadHeading <= auditHeading ||
		!strings.Contains(web[auditHeading:workloadHeading], "VM.Audit") ||
		strings.Contains(web[auditHeading:workloadHeading], "VM.Console") ||
		!strings.Contains(web[workloadHeading:], "VM.Console") ||
		!strings.Contains(web, `class="setup-actions"`) {
		t.Fatal("review must keep grants in their own groups and actions in a shared row")
	}

	wrong := url.Values{"draft": {"draft"}, "csrf": {"fixture"}, "action": {"enroll"}, "image_storage": {"other"}}
	if response := request("POST", wrong, true); response.Code != http.StatusConflict {
		t.Fatal("stale storage review unexpectedly triggered enrollment")
	}
}

func TestProviderRestartKeepsTaskAndDoesNotReplay(t *testing.T) {
	dir := t.TempDir()
	p, err := openProvider(dir)
	if err != nil {
		t.Fatal(err)
	}
	p.state.Job = &providerJob{Status: "running", Phase: "waiting-create", Task: "UPID:node:create"}
	if err := p.save(); err != nil {
		t.Fatal(err)
	}
	p.cancel()
	next, err := openProvider(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer next.cancel()
	if job := next.view("", nil).State.Job; job.Status != "interrupted" || job.Task != "UPID:node:create" {
		t.Fatalf("lost interrupted operation: %+v", job)
	}
	credentials := filepath.Join(dir, providerSecretsFile)
	if err := os.WriteFile(credentials, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	// Creation permissions are filtered by umask. Expose only this dummy file.
	if err := os.Chmod(credentials, 0644); err != nil {
		t.Fatal(err)
	}
	if unsafe, err := openProvider(dir); err == nil {
		unsafe.cancel()
		t.Fatal("accepted exposed provider credential file")
	}
}
