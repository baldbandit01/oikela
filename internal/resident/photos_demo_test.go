//go:build oikela_photos_demo

package resident

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"oikela/internal/household"
)

func TestDemoPhotosIsolation(t *testing.T) {
	p, a, link := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "controller", PhotosID: "photos"})
	owner := httptest.NewRecorder()
	if err := a.signInAs(owner, "OIDC", link); err != nil {
		t.Fatal(err)
	}
	identity := owner.Result().Cookies()[0].Value
	const origin = "http://127.0.0.1:18794"
	const app = "http://photos.localhost:18794"
	b := demoBridge{host: p.listenerHost, app: "photos.localhost:18794", p: p, access: a, csrf: "csrf", sessions: map[string]demoSession{}}
	calls := 0
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "" || strings.Contains(r.Header.Get("Cookie"), "private") || !strings.Contains(r.Header.Get("Cookie"), "immich_access_token=fixture") {
			t.Error("unsafe upstream headers")
		}
		w.Header().Set("Set-Cookie", "secret=private")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.WriteHeader(200)
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	b.sessions["once"] = demoSession{controller: identity, token: "fixture", expires: time.Now().Add(time.Minute), pending: true, client: upstream.Client(), upstream: target}
	request := func(method, path, from, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader("ticket=once"))
		r.Host = b.app
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", from)
		r.Header.Set("Authorization", "Bearer private")
		r.AddCookie(&http.Cookie{Name: "unrelated", Value: "private"})
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: key})
		w := httptest.NewRecorder()
		b.serve(w, r)
		return w
	}
	if request("POST", ticketPath, "https://elsewhere.test", "").Code != 403 || request("GET", "/photos", "", "once").Code != 401 {
		t.Fatal("pending grant was usable")
	}
	w := request("POST", ticketPath, origin, "")
	if w.Code != 303 || request("POST", ticketPath, origin, "").Code != 403 {
		t.Fatal("ticket reuse")
	}
	key := ""
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie && c.HttpOnly {
			key = c.Value
		}
	}
	if key == "" || key == "once" || key == "fixture" {
		t.Fatal("session isolation")
	}
	if request("POST", "/api/assets", "https://elsewhere.test", key).Code != 403 {
		t.Fatal("foreign mutation")
	}
	w = request("GET", "/photos", "", key)
	if w.Code != 200 || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("proxy bounds", w.Code)
	}
	a.mu.Lock()
	delete(a.sessions, identity)
	a.mu.Unlock()
	if request("GET", "/api/users/me", "", key).Code != 401 || calls != 1 {
		t.Fatal("session outlived owner")
	}
}

func TestDemoOpenOnlyAfterRegistration(t *testing.T) {
	p, a, _ := completedPhotosFixture(t, "example.test", household.Clients{Owner: "123", ControllerID: "controller"})
	h := handlerWithIdentity(a.controller, p, a, p.listenerHost, "", "csrf", "", nil)
	get := func(host string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", openPath, nil)
		r.Host = host
		h.ServeHTTP(w, r)
		return w
	}
	if get(p.listenerHost).Code != 404 {
		t.Fatal("no app")
	}
	p.state.HomePhotos = &homePhotosOperation{Status: "waiting", Phase: "owner", Review: photosReview(p.state.HomePreparation)}
	w := get(p.listenerHost)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Sign in and open Photos") || strings.Contains(w.Body.String(), "example.test") || !strings.Contains(w.Header().Get("Content-Security-Policy"), "form-action 'self'") {
		t.Fatal("login page")
	}
	if get("photos.localhost:18794").Code != 401 || get("example.test").Code != 403 {
		t.Fatal("wrong origin")
	}
}
