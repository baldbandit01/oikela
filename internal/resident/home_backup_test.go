package resident

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

func TestHouseholdArchiveRequiresCompleteOperationAndRecovery(t *testing.T) {
	const id = "abcdef0123456789abcdef01"
	const verifier = "verified-recovery-fixture"
	build := func(marker string, portal bool, originals ...string) []byte {
		t.Helper()
		var buffer bytes.Buffer
		archive := tar.NewWriter(&buffer)
		add := func(name, value string) {
			t.Helper()
			if err := writeCaptureEntry(archive, name, []byte(value)); err != nil {
				t.Fatal(err)
			}
		}
		if err := archive.WriteHeader(&tar.Header{Name: "guest/library", Typeflag: tar.TypeDir, Mode: 0700}); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"guest/photos.dump", "guest/identity.dump"} {
			add(name, "PGDMP"+strings.Repeat("x", 1024))
		}
		for _, name := range []string{"guest/compose.yaml", "guest/compose.access.yaml", "guest/photos-config.json", "guest/identity/compose.yaml", "guest/identity/.env", "guest/login-client.pat", "controller/" + providerStateFile, "controller/" + providerSecretsFile, "controller/" + oidcSettingsFile, "controller/" + householdCertificateFile, "controller/" + householdIdentityFile, "controller/" + dnsCredentialsFile} {
			add(name, "fixture")
		}
		if portal {
			for _, name := range []string{"guest/oikela-home-portal/config.json", "guest/oikela-home-portal/oikela", "guest/oikela-home-portal.service"} {
				add(name, "fixture")
			}
		}
		for _, name := range originals {
			add("guest/library/"+name, "photo")
		}
		add("guest/guest-capture", id+"\n")
		add("controller/recovery.sha256", verifier)
		if marker != "" {
			add("capture-complete", marker+"\n")
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		return buffer.Bytes()
	}
	if err := verifyHouseholdArchive(bytes.NewReader(build(id, true)), id, verifier, true); err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{
		{"same.jpg", "same.jpg"}, {"album", "album/photo.jpg"},
		{"album/photo.jpg", "album"}, {"album/../photo.jpg"},
	} {
		data := build(id, true, names...)
		if !errors.Is(verifyHouseholdArchive(bytes.NewReader(data), id, verifier, true), errInvalidHouseholdArchive) {
			t.Errorf("verified a library that cannot be restored: %q", names)
		}
	}
	if err := verifyHouseholdArchive(bytes.NewReader(build(id, true, "a/photo.jpg", "b/photo.jpg")), id, verifier, true); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, marker, verifier string
		portal                 bool
	}{
		{"partial", "", verifier, true}, {"another operation", "000000000000000000000000", verifier, true}, {"unverified recovery", id, "wrong-verifier", true}, {"missing canonical home", id, verifier, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := verifyHouseholdArchive(bytes.NewReader(build(test.marker, test.portal)), id, test.verifier, true); !errors.Is(err, errInvalidHouseholdArchive) {
				t.Fatalf("archive should not qualify: %v", err)
			}
		})
	}
}

func TestWelcomeRequiresVerifiedBackupReceipt(t *testing.T) {
	op := homePreparation{Status: "complete", Phase: "complete"}
	if op.complete() {
		t.Fatal("welcome permitted without an executed backup")
	}
	op.Receipt = backup.Receipt{SnapshotID: "fixture-snapshot", SHA256: strings.Repeat("a", 64)}
	if op.complete() {
		t.Fatal("welcome permitted without independently verified backup time")
	}
	op.BackupVerifiedAt = time.Now()
	if !op.complete() {
		t.Fatal("verified complete operation should be able to reach Welcome")
	}
	op.Status = "interrupted"
	if op.complete() {
		t.Fatal("interrupted preparation must remain recoverable")
	}
}

func TestRecoveryReceiptRequiresSessionAndKeepsLastVerifiedPoint(t *testing.T) {
	c := openFixture(t, filepath.Join(t.TempDir(), "state"))
	defer c.Close()
	if _, err := c.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	timestamp := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	latest := backup.Receipt{SnapshotID: strings.Repeat("a", 32), SHA256: strings.Repeat("b", 64)}
	p := &providerControl{state: providerState{
		HomePreparation: &homePreparation{
			Status: "complete", Phase: "complete", BackupVerifiedAt: timestamp.Add(-24 * time.Hour),
			Receipt: backup.Receipt{SnapshotID: strings.Repeat("c", 32), SHA256: strings.Repeat("d", 64)},
		},
		HomeProtection: &householdProtection{
			Status: "interrupted", Receipt: latest, VerifiedAt: timestamp, Detail: "internal failure information",
		},
	}}
	const host = "127.0.0.1:18794"
	identity := newIdentityAccess(c)
	handler := handlerWithIdentity(c, p, identity, host, "", "fixture", "", nil)
	query := ""
	send := func(method string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+"/home/protection/recovery-receipt"+query, nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := send(http.MethodGet, nil); w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), latest.SnapshotID) {
		t.Fatalf("unexpected anonymous recovery response: %d", w.Code)
	}
	query = "?format=copy"
	if w := send(http.MethodGet, nil); w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), latest.SnapshotID) {
		t.Fatal("anonymous recovery download")
	}
	query = ""
	signIn := httptest.NewRecorder()
	if err := identity.signIn(signIn, "local recovery"); err != nil {
		t.Fatal(err)
	}
	cookie := signIn.Result().Cookies()[0]
	w := send(http.MethodGet, cookie)
	var receipt struct {
		backup.Receipt
		VerifiedAt time.Time
	}
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" ||
		!strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") ||
		json.Unmarshal(w.Body.Bytes(), &receipt) != nil || receipt.Receipt != latest || !receipt.VerifiedAt.Equal(timestamp) ||
		strings.Contains(w.Body.String(), p.state.HomeProtection.Detail) {
		t.Fatalf("invalid recovery receipt: %d %s", w.Code, w.Body.String())
	}
	if w := send(http.MethodPost, cookie); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unexpected receipt POST response: %d", w.Code)
	}
	query = "?format=guide"
	if w := send(http.MethodGet, nil); w.Code != http.StatusUnauthorized || strings.Contains(w.Body.String(), latest.SnapshotID) {
		t.Fatal("guide available without browser session")
	}
	if w := send(http.MethodPost, cookie); w.Code != http.StatusMethodNotAllowed {
		t.Fatal("guide accepted POST")
	}
	guide := send(http.MethodGet, cookie)
	if guide.Code != 200 || guide.Header().Get("Cache-Control") != "no-store" || guide.Header().Get("Content-Type") != "text/plain; charset=utf-8" || guide.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(guide.Header().Get("Content-Disposition"), "Oikela-recovery-guide.txt") {
		t.Fatal("unexpected guide response")
	}
	body := guide.Body.String()
	if !strings.HasSuffix(body, w.Body.String()) || strings.Contains(body, p.state.HomeProtection.Detail) || !strings.Contains(body, "Coverage unknown") || !strings.Contains(body, "Capture time unknown") {
		t.Fatal("guide must preserve exact receipt and uncertainty")
	}

}

func fixtureProfileArchive(t *testing.T, id, verifier, skip, marker string, systemTrust bool, extra map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := tar.NewWriter(&buffer)
	entries := map[string]string{
		"guest/archive-profile":                  marker,
		"guest/identity.dump":                    "PGDMP" + strings.Repeat("x", 1024),
		"guest/identity/compose.yaml":            "fixture",
		"guest/identity/.env":                    "fixture",
		"guest/identity/routes.yaml":             "fixture",
		"guest/identity/ca.pem":                  "fixture",
		"guest/identity/tls.pem":                 "fixture",
		"guest/identity/tls.key":                 "fixture",
		"guest/login-client.pat":                 "fixture",
		"guest/oikela-home-portal/config.json":   "fixture",
		"guest/oikela-home-portal/oikela":        "fixture",
		"guest/oikela-home-portal/operation":     "fixture",
		"guest/oikela-home-portal.service":       "fixture",
		"guest/guest-capture":                    id + "\n",
		"controller/" + providerStateFile:        "fixture",
		"controller/" + providerSecretsFile:      "fixture",
		"controller/" + oidcSettingsFile:         "fixture",
		"controller/" + householdCertificateFile: "fixture",
		"controller/" + householdIdentityFile:    "fixture",
		"controller/" + dnsCredentialsFile:       "fixture",
		"controller/recovery.sha256":             verifier,
		"capture-complete":                       id + "\n",
	}
	if systemTrust {
		entries["guest/identity/ca.pem"] = "system\n"
		entries["controller/"+homeACMEFile] = `{"Domain":"home.example","Directory":"https://ca.example/directory","AccountID":"https://ca.example/account/1","AccountKey":"YQ==","DNS":{"Zone":"home.example."}}`
	}
	if marker == string(coreWithPhotosArchive)+"\n" {
		for _, name := range []string{"guest/compose.yaml", "guest/compose.access.yaml", "guest/photos-config.json", "guest/.env", "guest/.photos-admin.json", "guest/oauth-ca.pem"} {
			entries[name] = "reviewed optional app data"
		}
		entries["guest/photos.dump"] = "PGDMP" + strings.Repeat("x", 1024)
		if err := archive.WriteHeader(&tar.Header{Name: "guest/library", Mode: 0700, Typeflag: tar.TypeDir}); err != nil {
			t.Fatal(err)
		}
	}
	for name, value := range extra {
		entries[name] = value
	}
	for name, value := range entries {
		if name != skip {
			if err := writeCaptureEntry(archive, name, []byte(value)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestCoreArchiveRequiresExplicitProfileAndCoreRecovery(t *testing.T) {
	const id = "abcdef0123456789abcdef01"
	const verifier = "recovery-fixture"
	build := func(skip, marker string, systemTrust ...bool) []byte {
		t.Helper()
		return fixtureProfileArchive(t, id, verifier, skip, marker, len(systemTrust) == 1 && systemTrust[0], nil)
	}
	core := build("", "core-v1\n")
	if err := verifyHouseholdArchiveProfile(bytes.NewReader(core), id, verifier, true, coreOnlyArchive); err != nil {
		t.Fatal(err)
	}
	if err := verifyHouseholdArchive(bytes.NewReader(core), id, verifier, true); !errors.Is(err, errInvalidHouseholdArchive) {
		t.Fatal("a Photos-required legacy capture must never silently become a core-only capture")
	}
	for _, missing := range []string{"guest/archive-profile", "guest/identity.dump", "guest/oikela-home-portal/config.json", "guest/identity/tls.key", "controller/recovery.sha256"} {
		if err := verifyHouseholdArchiveProfile(bytes.NewReader(build(missing, "core-v1\n")), id, verifier, true, coreOnlyArchive); !errors.Is(err, errInvalidHouseholdArchive) {
			t.Fatalf("core capture accepted without %s", missing)
		}
	}
	if err := verifyHouseholdArchiveProfile(bytes.NewReader(build("", "wrong-profile\n")), id, verifier, true, coreOnlyArchive); !errors.Is(err, errInvalidHouseholdArchive) {
		t.Fatal("accepted mismatched profile")
	}
	if err := verifyHouseholdArchiveProfile(bytes.NewReader(build("", "core-v1\n", true)), id, verifier, true, coreOnlyArchive); err != nil {
		t.Fatalf("system-trusted capture did not include a verified account record: %v", err)
	}
	if err := verifyHouseholdArchiveProfile(bytes.NewReader(build("controller/"+homeACMEFile, "core-v1\n", true)), id, verifier, true, coreOnlyArchive); !errors.Is(err, errInvalidHouseholdArchive) {
		t.Fatal("a system-trusted capture was accepted without certificate authority recovery credentials")
	}
	postPhotos := string(coreWithPhotosArchive) + "\n"
	if err := verifyHouseholdArchiveProfile(bytes.NewReader(build("", postPhotos)), id, verifier, true, coreWithPhotosArchive); err != nil {
		t.Fatalf("core and Photos archive did not verify: %v", err)
	}
	if err := verifyHouseholdArchiveProfile(bytes.NewReader(build("guest/photos.dump", postPhotos)), id, verifier, true, coreWithPhotosArchive); !errors.Is(err, errInvalidHouseholdArchive) {
		t.Fatal("a post-install archive was accepted without the Photos database")
	}
	if err := verifyHouseholdArchiveProfile(bytes.NewReader(build("", postPhotos)), id, verifier, true, coreOnlyArchive); !errors.Is(err, errInvalidHouseholdArchive) {
		t.Fatal("a post-install archive was mistaken for the core-only archive")
	}
}

func TestCoreWelcomeRequiresIndependentReadinessEvidence(t *testing.T) {
	now := time.Now()
	op := homePreparation{
		Plan: homePreparationPlan{CoreOnly: true}, Status: "complete", Phase: "complete",
		BackupVerifiedAt: now, Receipt: backup.Receipt{SnapshotID: "fixture", SHA256: strings.Repeat("a", 64)},
	}
	if op.complete() {
		t.Fatal("core Welcome allowed before owner access, recovery and setup retirement")
	}
	op.AccessVerifiedAt = now
	op.RecoveryVerifiedAt = now
	if op.complete() {
		t.Fatal("core Welcome allowed before setup access retirement")
	}
	op.SetupRetiredAt = now
	if !op.complete() {
		t.Fatal("core-only home with required readiness evidence cannot reach Welcome")
	}
	if op.Plan.archiveProfile() != coreOnlyArchive || (homePreparationPlan{}).archiveProfile() != legacyPhotosArchive {
		t.Fatal("archive profile must follow persisted operation, not guest file presence")
	}
}

func TestOriginalReceiptGuidance(t *testing.T) {
	p, access := syntheticHome(t, false)
	page, receipt := protectionViews(t, p, access)
	for _, text := range []string{"only the backup shown above", "older receipt", "after each verified backup", "backup password", "certificate fingerprint", "account name", "device name", "independent recovery password"} {
		if !strings.Contains(page, text) {
			t.Errorf("missing recovery guidance %q", text)
		}
	}
	if strings.Contains(receipt, "password") || strings.Contains(receipt, "fingerprint") {
		t.Fatal("credential guidance belongs outside the receipt")
	}
}
