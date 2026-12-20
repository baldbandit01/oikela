//go:build oikela_photos_demo

package resident

import (
	"context"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"oikela/internal/household"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const demoPhotos = true
const openPath = "/home/photos/open"
const ticketPath = "/_oikela/enter"
const sessionCookie = "oikela_demo_library"

func demoAvailable(op *homePhotosOperation) bool {
	return op != nil && (op.Status == "ready" || op.Phase == "owner" || op.Phase == "backup")
}

type demoSession struct {
	controller, token string
	expires           time.Time
	pending           bool
	client            *http.Client
	upstream          *url.URL
}
type demoBridge struct {
	people          memberAccess
	host, app, csrf string
	p               *providerControl
	access          *identityAccess
	mu              sync.Mutex
	sessions        map[string]demoSession
}

func newDemoAccess(p *providerControl, a *identityAccess, host, csrf string) func(http.ResponseWriter, *http.Request) bool {
	h, port, err := net.SplitHostPort(host)
	if err != nil || h != "127.0.0.1" || p == nil || csrf == "" {
		return nil
	}
	b := &demoBridge{host: host, app: "photos.localhost:" + port, p: p, access: a, csrf: csrf, sessions: map[string]demoSession{}}
	if p.ctx != nil {
		go b.expire(p.ctx)
	}
	return func(w http.ResponseWriter, r *http.Request) bool {
		if r.Host == b.app {
			b.serve(w, r)
			return true
		}
		if r.Host == host && (r.URL.Path == peoplePath || r.URL.Path == joinPath || r.URL.Path == picturePath) {
			b.members(w, r)
			return true
		}
		if r.Host == host && r.URL.Path == openPath {
			b.open(w, r)
			return true
		}
		return false
	}
}

var demoPage = template.Must(template.New("open").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Open Photos · Oikela</title><link rel="stylesheet" href="/brand/css/tokens.css"><link rel="stylesheet" href="/direction-d.css"></head>
<body class="direction-d"><main class="dd-main dd-setup"><section class="dd-panel">
{{if .Ticket}}
<h1>Opening Photos…</h1><p>Return to Oikela after your first visit to verify your library backup.</p>
<form method="post" action="{{.Destination}}"><input type="hidden" name="ticket" value="{{.Ticket}}"><button class="dd-button">Continue to Photos</button></form>
<script nonce="{{.Nonce}}">document.forms[0].requestSubmit()</script>
{{else}}
<div class="dd-intro"><h1>Open Photos</h1><p>Use your everyday owner password to open your library through this connection. Keep the connection open while using Photos.</p></div>
{{if .Error}}<p class="dd-alert" role="alert">{{.Error}}</p>{{end}}
<form class="dd-form" method="post" action="/home/photos/open">
<input type="hidden" name="csrf" value="{{.CSRF}}">
<label class="dd-field">Owner password<input name="password" id="pw" autocomplete="current-password" type="password" maxlength="128" required></label>
<div class="dd-actions"><button type="button" class="dd-button dd-secondary" id="toggle" aria-controls="pw">Show password</button>
<button class="dd-button">Sign in and open Photos</button></div>
<p role="status"></p></form>
<script nonce="{{.Nonce}}">const p=document.getElementById("pw"),t=document.getElementById("toggle");function hide(){p.type="password";t.textContent="Show password"} t.onclick=()=>{if(p.type==="text"){hide()}else{p.type="text";t.textContent="Hide password"}};document.forms[0].onsubmit=()=>{hide();document.querySelector("[role=status]").textContent="Opening your library…"};window.onpageshow=()=>{hide();p.value="";document.querySelector("[role=status]").textContent=""}</script>
{{end}}
<p><a href="/home/photos">Back to Photos setup</a></p></section></main></body></html>`))

func (b *demoBridge) open(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	v := b.p.view("", nil)
	link, err := b.access.record()
	if err != nil || !b.access.isManagedOwner(link) || !demoAvailable(v.State.HomePhotos) || photosReview(v.State.HomePreparation) == "" || !equal(v.State.HomePhotos.Review, photosReview(v.State.HomePreparation)) || b.host != b.p.listenerHost {
		http.NotFound(w, r)
		return
	}
	nonce, err := secret()
	if err != nil {
		http.Error(w, "Try again", 503)
		return
	}
	m := struct{ Ticket, Destination, CSRF, Nonce, Error string }{Destination: "http://" + b.app + ticketPath, CSRF: b.csrf, Nonce: nonce}
	targets := "'self'"
	status := 200
	switch r.Method {
	case "GET":
	case "POST":
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+b.host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), b.csrf) {
			http.Error(w, "Reload Photos and try again.", 403)
			return
		}
		m.Ticket, m.Error = b.authorize(w, r, v, link)
		if m.Ticket == "" {
			status = 400
		} else {
			w.Header().Set("Referrer-Policy", "origin")
			targets = "http://" + b.app
		}
	default:
		http.Error(w, "Method not allowed", 405)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"'; style-src 'self'; font-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action "+targets)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = demoPage.Execute(w, m)
}

func (b *demoBridge) authorize(w http.ResponseWriter, r *http.Request, v providerView, link identityLink) (string, string) {
	const retry = "Couldn’t open the library. Check that Photos is running and try again."
	p := b.p
	password := r.PostForm.Get("password")
	job := v.State.Job
	if job == nil || password == "" || !utf8.ValidString(password) || utf8.RuneCountInString(password) > 128 {
		return "", retry
	}
	var id householdIdentity
	var cert household.Certificate
	addr, err := netip.ParsePrefix(job.Review.Plan.Address)
	if err != nil || readPrivateJSON(p.dir, householdIdentityFile, &id) != nil || !id.ProvisioningRetired || id.Bootstrap.Activation != "" || id.Address != addr.Addr().String() || id.Domain != v.State.HomePreparation.Plan.Home.Domain || id.Clients.PhotosID == "" ||
		link != (identityLink{Issuer: "https://auth." + id.Domain, ClientID: id.Clients.ControllerID, Subject: id.Clients.Owner}) || readPrivateJSON(p.dir, householdCertificateFile, &cert) != nil || cert.Domain != id.Domain {
		return "", retry
	}
	cl, err := household.IdentityClient(cert, id.Address)
	if err != nil {
		return "", retry
	}
	appHost := "photos." + id.Domain
	app, err := household.ServiceClient(cert, id.Address, appHost)
	if err != nil {
		return "", retry
	}
	ctx, cancel := context.WithTimeout(r.Context(), 75*time.Second)
	defer cancel()
	pat, err := p.householdServiceToken(ctx, job.Review.Plan, job.HostKey, true)
	if err != nil {
		return "", retry
	}
	login := household.NewSetupLogin(cl, id.Domain, pat)
	if login.Authenticate(ctx, link.Subject, "", password) != nil {
		return "", "Couldn’t confirm your sign-in. Use your owner password and try again."
	}
	if err := b.access.finishOwnerLogin(w, r.WithContext(ctx), link, false, login, "", p.startHouseholdPhotos); err != nil {
		return "", "Owner sign-in could not be verified. Return to Photos setup."
	}
	var session string
	for _, c := range (&http.Response{Header: w.Header()}).Cookies() {
		if c.Name == "oikela_session" {
			session = c.Value
		}
	}
	if session == "" {
		return "", retry
	}
	token, err := login.OpenDemoPhotos(ctx, app, id.Domain, id.Clients.PhotosID)
	if err != nil {
		return "", "Your owner sign-in worked, but Photos couldn’t finish signing in. Return to Photos setup."
	}
	lease := demoSession{controller: session, token: token, pending: true, client: app, upstream: &url.URL{Scheme: "https", Host: appHost}}
	issued := false
	defer func() {
		if !issued {
			lease.close()
		}
	}()
	if p.verifyPhotosOwner(ctx, job.Review.Plan, job.HostKey, "owner@"+id.Domain, link.Subject) != nil {
		return "", "Photos opened a session but the owner link could not be verified."
	}
	ticket, err := secret()
	if err != nil {
		return "", retry
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.sessions) >= 64 {
		return "", retry
	}
	lease.expires = time.Now().Add(45 * time.Second)
	b.sessions[ticket] = lease
	issued = true
	return ticket, ""
}

// Expire the upstream session as well as the local capability. A disconnected
// guest may not accept logout, so local authorization never depends on it.
func (s demoSession) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.upstream.String()+"/api/auth/logout", strings.NewReader("{}"))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "immich_access_token", Value: s.token})
	req.AddCookie(&http.Cookie{Name: "immich_auth_type", Value: "oauth"})
	if res, err := s.client.Do(req); err == nil {
		io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		res.Body.Close()
	}
	s.client.CloseIdleConnections()
}
func (b *demoBridge) expire(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
		b.people.Lock()
		if ctx.Err() != nil || !time.Now().Before(b.people.lease.expires) {
			b.people.clear()
		}
		b.people.Unlock()
		var expired []demoSession
		b.mu.Lock()
		for k, s := range b.sessions {
			if ctx.Err() != nil || !b.active(s) {
				expired = append(expired, s)
				delete(b.sessions, k)
			}
		}
		b.mu.Unlock()
		for _, s := range expired {
			s.close()
		}
		if ctx.Err() != nil {
			return
		}
	}
}

func (b *demoBridge) active(s demoSession) bool {
	if !time.Now().Before(s.expires) {
		return false
	}
	b.access.mu.Lock()
	owner, ok := b.access.sessions[s.controller]
	b.access.mu.Unlock()
	return ok && owner.method == "OIDC" && owner.active(time.Now()) && b.access.currentPrincipal(owner)
}
func (b *demoBridge) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	origin := r.Header.Get("Origin")
	if r.URL.IsAbs() || r.Method == "CONNECT" || r.Method == "TRACE" {
		http.Error(w, "Invalid request", 400)
		return
	}
	if r.URL.Path == ticketPath {
		r.Body = http.MaxBytesReader(w, r.Body, 512)
		if r.Method != "POST" || origin != "http://"+b.host || r.ParseForm() != nil {
			http.Error(w, "Open Photos through Oikela.", 403)
			return
		}
		ticket := r.PostForm.Get("ticket")
		key, err := secret()
		if err != nil {
			http.Error(w, "Try again", 503)
			return
		}
		b.mu.Lock()
		s, ok := b.sessions[ticket]
		if !ok || !s.pending || !b.active(s) {
			b.mu.Unlock()
			http.Error(w, "This link expired. Open Photos again from Oikela.", 403)
			return
		}
		delete(b.sessions, ticket)
		s.pending = false
		s.expires = time.Now().Add(setupInactivityTimeout)
		b.sessions[key] = s
		b.mu.Unlock()
		for name, value := range map[string]string{sessionCookie: key, "immich_is_authenticated": "true"} {
			http.SetCookie(w, &http.Cookie{Name: name, Value: value, HttpOnly: name == sessionCookie, Path: "/", SameSite: http.SameSiteLaxMode, MaxAge: int(setupInactivityTimeout.Seconds())})
		}
		http.Redirect(w, r, "/photos", http.StatusSeeOther)
		return
	}
	if (origin != "" || r.Method != "GET" && r.Method != "HEAD" || r.Header.Get("Upgrade") != "") && origin != "http://"+b.app {
		http.Error(w, "Use your Photos window.", 403)
		return
	}
	cookie, err := r.Cookie(sessionCookie)
	var s demoSession
	if err == nil {
		b.mu.Lock()
		s = b.sessions[cookie.Value]
		b.mu.Unlock()
	}
	if s.pending || s.token == "" || !b.active(s) {
		if r.Method == "GET" && strings.Contains(r.Header.Get("Accept"), "text/html") {
			http.Redirect(w, r, "http://"+b.host+openPath, http.StatusSeeOther)
		} else {
			http.Error(w, "Open Photos again from Oikela.", 401)
		}
		return
	}
	// No general-purpose proxy. Fix the destination, credentials and trust roots.
	// Drop client credentials, routing headers and cross-origin permissions.
	proxy := httputil.ReverseProxy{Transport: s.client.Transport, Rewrite: func(pr *httputil.ProxyRequest) {
		pr.SetURL(s.upstream)
		pr.Out.Host = s.upstream.Host
		for name := range pr.Out.Header {
			lower := strings.ToLower(name)
			if strings.HasPrefix(lower, "x-forwarded-") || strings.HasPrefix(lower, "x-immich-") && lower != "x-immich-checksum" || lower == "authorization" || lower == "x-api-key" || lower == "cookie" || lower == "referer" || lower == "origin" {
				pr.Out.Header.Del(name)
			}
		}
		if origin != "" {
			pr.Out.Header.Set("Origin", s.upstream.String())
		}
		pr.Out.AddCookie(&http.Cookie{Name: "immich_access_token", Value: s.token})
		pr.Out.AddCookie(&http.Cookie{Name: "immich_auth_type", Value: "oauth"})
		pr.Out.AddCookie(&http.Cookie{Name: "immich_is_authenticated", Value: "true"})
	}, ModifyResponse: func(res *http.Response) error {
		for k := range res.Header {
			if strings.HasPrefix(strings.ToLower(k), "access-control-") {
				res.Header.Del(k)
			}
		}
		for _, k := range []string{"Set-Cookie", "Clear-Site-Data", "Strict-Transport-Security", "Cache-Control", "Referrer-Policy", "Alt-Svc", "X-Frame-Options"} {
			res.Header.Del(k)
		}
		if loc := res.Header.Get("Location"); loc != "" {
			dest, err := res.Location()
			if err != nil || dest.Scheme != "https" || dest.Host != s.upstream.Host || dest.User != nil {
				return http.ErrNotSupported
			}
			res.Header.Set("Location", "http://"+b.app+dest.RequestURI())
		}
		if r.URL.Path == "/api/auth/logout" && res.StatusCode < 300 {
			b.mu.Lock()
			delete(b.sessions, cookie.Value)
			b.mu.Unlock()
			for _, name := range []string{sessionCookie, "immich_is_authenticated"} {
				res.Header.Add("Set-Cookie", (&http.Cookie{Name: name, Path: "/", MaxAge: -1}).String())
			}
		}
		return nil
	}, ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "Photos is unavailable. Return to Oikela and try again.", 502)
	}}
	ctx, cancel := context.WithDeadline(r.Context(), s.expires)
	defer cancel()
	proxy.ServeHTTP(w, r.WithContext(ctx))
}
