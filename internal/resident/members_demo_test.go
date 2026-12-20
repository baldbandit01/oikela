//go:build oikela_photos_demo

package resident

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

func TestMemberBoundaries(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "controller", PhotosID: "photos"})
	p.state.HomePhotos = &homePhotosOperation{Status: "ready", Review: photosReview(p.state.HomePreparation)}
	owner := httptest.NewRecorder()
	if err := a.signInAs(owner, "OIDC", link); err != nil {
		t.Fatal(err)
	}
	h := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	base := "http://" + p.listenerHost
	request := func(path, origin, action string, signed bool, want int) string {
		t.Helper()
		method := "GET"
		if action != "" {
			method = "POST"
		}
		form := url.Values{"action": {action}, "csrf": {"csrf"}, "password": {"test-only"}, "code": {strings.Repeat("a", 64)}}
		r := httptest.NewRequest(method, base+path, strings.NewReader(form.Encode()))
		r.URL.Scheme = ""
		r.URL.Host = ""
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if signed {
			for _, c := range owner.Result().Cookies() {
				r.AddCookie(c)
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "test-only") {
			t.Fatalf("unexpected %s %s response %d", method, path, w.Code)
		}
		return w.Body.String()
	}
	request(peoplePath, base, "invite", false, 403)
	request(peoplePath, "http://elsewhere.test", "invite", true, 403)
	if !strings.Contains(request(peoplePath, base, "", true, 200), "Create invitation") {
		t.Fatal("missing invitation")
	}
	m := memberRecord{Home: link, Subject: "456", State: "pending", Expires: time.Now().Add(-time.Second), CodeHash: memberDigest([]byte(strings.Repeat("a", 64)))}
	if err := m.save(p.dir); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request(peoplePath, base, "", true, 200), "expired") {
		t.Fatal("missing expiry")
	}
	request(joinPath, base, "accept", false, 403)
	request(peoplePath, base, "remove", true, 409)
	request(picturePath, base, "", true, 403)
	// The signed-in owner should only see success for the selected
	// verified copy if it covers Photos and started after removal.
	now := time.Now().UTC()
	m.State, m.Removed = "removed", now.Add(-time.Hour)
	if err := m.save(p.dir); err != nil {
		t.Fatal(err)
	}
	hp := verifiedProtection(backup.Receipt{SnapshotID: "latest", SHA256: strings.Repeat("b", 64)},
		captureWindow{Start: now.Add(-time.Minute), End: now.Add(-time.Second)}, now)
	p.state.HomeProtection = hp
	for _, tc := range []struct {
		name    string
		profile householdArchiveProfile
		want    bool
	}{
		{"unknown", "", false},
		{"core only", coreOnlyArchive, false},
		{"combined", coreWithPhotosArchive, true},
		{"failed save", coreWithPhotosArchive, false},
	} {
		hp.VerifiedProfile = tc.profile
		if tc.name == "failed save" {
			p.fatal = context.Canceled
		}
		body := request(peoplePath, base, "", true, 200)
		p.fatal = nil
		if strings.Contains(body, "A new backup was verified after removal") != tc.want ||
			strings.Contains(body, "Check backup") == tc.want {
			t.Errorf("%s: wrong protection message on People", tc.name)
		}
	}
	m.Home.Subject = "other-home"
	if err := m.save(p.dir); err != nil {
		t.Fatal(err)
	}
	request(joinPath, base, "", false, 503)
}
func TestMemberRemovalReconciliation(t *testing.T) {
	const user = "11111111-1111-4111-8111-111111111111"
	const album = "22222222-2222-4222-8222-222222222222"
	dir := t.TempDir()
	m := memberRecord{User: user, Album: album, State: "blocked"}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		switch calls {
		case 1:
			fmt.Fprintf(w, `{"id":"%s","albumUsers":[{"user":{"id":"%s"},"role":"viewer"}]}`, album, user)
		case 2:
			if r.Method != "DELETE" || r.URL.Path != "/api/albums/"+album+"/user/"+user {
				t.Error("incorrect removal target")
			}
			w.WriteHeader(503)
		case 3:
			w.WriteHeader(503)
		case 4:
			fmt.Fprintf(w, `{"id":"%s","albumUsers":[]}`, album)
		default:
			t.Error("unexpected additional action")
		}
	}))
	defer server.Close()
	s := memberService{app: server.Client(), base: server.URL}
	if s.remove(context.Background(), dir, &m, "test") == nil || m.State != "blocked" {
		t.Fatal("ambiguous removal claimed success")
	}
	if s.remove(context.Background(), dir, &m, "test") != nil || m.State != "removed" {
		t.Fatal("retry did not reconcile")
	}
	var saved memberRecord
	if readPrivateJSON(dir, "photos-member.json", &saved) != nil || saved.Removed.IsZero() {
		t.Fatal("missing durable removal")
	}
}
func TestMemberBackupTiming(t *testing.T) {
	now := time.Date(2030, 1, 1, 10, 0, 0, 0, time.UTC)
	removed := now.Add(-time.Hour)
	m := memberRecord{State: "removed", Removed: removed}
	for _, tc := range []struct {
		name  string
		alter func(*memberRecord, *householdProtection)
		want  string
	}{
		{"after removal", nil, "verified"},
		{"overlap", func(_ *memberRecord, h *householdProtection) { h.Window.Start = removed.Add(-time.Minute) }, "pending"},
		{"same instant", func(_ *memberRecord, h *householdProtection) { h.Window.Start = removed }, "pending"},
		{"unknown start", func(_ *memberRecord, h *householdProtection) { h.Window.Start = time.Time{} }, "pending"},
		{"future check", func(_ *memberRecord, h *householdProtection) { h.VerifiedAt = now.Add(time.Second) }, "pending"},
		{"missing digest", func(_ *memberRecord, h *householdProtection) { h.Receipt.SHA256 = "" }, "pending"},
		{"unfinished removal", func(m *memberRecord, _ *householdProtection) { m.State = "blocked" }, "pending"},
		{"interrupted", func(_ *memberRecord, h *householdProtection) { h.Status = "interrupted" }, "pending"},
		{"retrying", func(_ *memberRecord, h *householdProtection) { h.Status = "running" }, "running"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := m
			h := verifiedProtection(backup.Receipt{SnapshotID: "snapshot", SHA256: strings.Repeat("c", 64)},
				captureWindow{Start: removed.Add(time.Second), End: now.Add(-time.Minute)}, now)
			h.VerifiedProfile = coreWithPhotosArchive
			if tc.alter != nil {
				tc.alter(&record, h)
			}
			view := providerView{State: providerState{HomeProtection: h}}
			if got := memberProtection(record, view, now); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}
