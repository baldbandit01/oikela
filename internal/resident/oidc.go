package resident

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"oikela/internal/household"
)

const oidcSettingsFile = "administrator-oidc.json"

//go:embed identity.html
var identityHTML string
var identityPage = adminTemplate("identity", identityHTML)

type identityLink struct {
	Issuer, ClientID, ClientSecret, Subject string
}

type identityFlow struct {
	linkSession     string
	link            identityLink
	linking         bool
	nonce, verifier string
	expires         time.Time
	photosReview    string
	returnTo        string
}

type loginSession struct {
	issuer, subject string
	method          string
	expires         time.Time
	lastActivity    time.Time
}

const setupInactivityTimeout = 45 * time.Minute

type identityAccess struct {
	mu         sync.Mutex
	controller *Controller
	flows      map[string]identityFlow
	sessions   map[string]loginSession
	client     *http.Client
	// The default enforces the recorded CA and household address. Tests may
	// supply an equally verified loopback transport on an ephemeral port.
	managedClientFactory func(household.Certificate, string) (*http.Client, error)
}

func newIdentityAccess(c *Controller) *identityAccess {
	return &identityAccess{controller: c, flows: map[string]identityFlow{}, sessions: map[string]loginSession{},
		client:               &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		managedClientFactory: household.IdentityClient}
}

func (a *identityAccess) record() (identityLink, error) {
	var link identityLink
	err := readPrivateJSON(a.controller.dir, oidcSettingsFile, &link)
	return link, err
}

func (a *identityAccess) signIn(w http.ResponseWriter, method string) error {
	return a.signInAs(w, method, identityLink{})
}

// Compare the principal independently of client credentials. Management and
// setup can use separate clients for the same administrator.
func (a *identityAccess) currentPrincipal(session loginSession) bool {
	if session.method != "OIDC" {
		return true
	}
	link, err := a.record()
	return err == nil && session.issuer != "" && session.subject != "" &&
		link.Issuer == session.issuer && link.Subject == session.subject
}

func (a *identityAccess) signInAs(w http.ResponseWriter, method string, link identityLink) error {
	id, err := secret()
	if err != nil {
		return err
	}
	now := time.Now()
	session := loginSession{method: method, issuer: link.Issuer, subject: link.Subject, expires: now.Add(8 * time.Hour), lastActivity: now}
	if !a.currentPrincipal(session) {
		return fmt.Errorf("the linked administrator changed. Sign in again")
	}
	if err := a.controller.recordAdministratorSignIn(method, now); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for key, value := range a.sessions {
		if !value.active(now) {
			delete(a.sessions, key)
		}
	}
	if len(a.sessions) >= 64 {
		return fmt.Errorf("too many open administrator sessions")
	}
	a.sessions[id] = session
	http.SetCookie(w, &http.Cookie{Name: "oikela_session", Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 8 * 60 * 60})
	return nil
}

func (s loginSession) active(now time.Time) bool {
	return now.Before(s.expires) && now.Sub(s.lastActivity) < setupInactivityTimeout
}

func (a *identityAccess) session(r *http.Request) string {
	cookie, err := r.Cookie("oikela_session")
	if err != nil {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	session := a.sessions[cookie.Value]
	now := time.Now()
	if !session.active(now) || !a.currentPrincipal(session) {
		delete(a.sessions, cookie.Value)
		return ""
	}
	// Browser-initiated navigations and same-origin form actions count as
	// activity; automatic refreshes and event-stream polling do not.
	if r.Header.Get("Sec-Fetch-User") == "?1" ||
		(r.Method == http.MethodPost && r.Header.Get("Origin") == "http://"+r.Host) {
		session.lastActivity = now
		a.sessions[cookie.Value] = session
	}
	return session.method
}

type setupSessionStatus struct {
	RemainingSeconds int64
	CanContinue      bool
}

// Polls only observe the session. A validated click may reset the idle timer
// during the warning period, but cannot move the absolute deadline.
func (a *identityAccess) setupSessionStatus(r *http.Request, extend bool) setupSessionStatus {
	cookie, err := r.Cookie("oikela_session")
	if err != nil {
		return setupSessionStatus{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[cookie.Value]
	now := time.Now()
	if !ok || !s.active(now) || !a.currentPrincipal(s) {
		delete(a.sessions, cookie.Value)
		return setupSessionStatus{}
	}
	const warning = 5 * time.Minute
	idle := s.lastActivity.Add(setupInactivityTimeout)
	canContinue := idle.Sub(now) <= warning && s.expires.Sub(now) > warning
	if extend && canContinue {
		s.lastActivity = now
		a.sessions[cookie.Value] = s
		idle = now.Add(setupInactivityTimeout)
		canContinue = false
	}
	remaining := min(idle.Sub(now), s.expires.Sub(now))
	return setupSessionStatus{RemainingSeconds: int64((remaining + time.Second - 1) / time.Second), CanContinue: canContinue}
}

func (a *identityAccess) logout(w http.ResponseWriter, r *http.Request) {
	a.logoutTo(w, r, "/")
}

func (a *identityAccess) logoutTo(w http.ResponseWriter, r *http.Request, destination string) {
	if cookie, err := r.Cookie("oikela_session"); err == nil {
		a.mu.Lock()
		delete(a.sessions, cookie.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "oikela_session", Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

func trustedIdentityURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}

func (a *identityAccess) oidcProvider(ctx context.Context, link identityLink, host string) (context.Context, *oidc.Provider, oauth2.Config, error) {
	issuer, err := url.Parse(link.Issuer)
	if err != nil || !trustedIdentityURL(link.Issuer) || issuer.RawQuery != "" || link.ClientID == "" {
		return ctx, nil, oauth2.Config{}, fmt.Errorf("enter an HTTPS issuer and a client ID")
	}
	client, err := a.managedIdentityClient(link)
	if err != nil {
		return ctx, nil, oauth2.Config{}, fmt.Errorf("could not load the household identity certificate")
	}
	ctx = oidc.ClientContext(ctx, client)
	provider, err := oidc.NewProvider(ctx, link.Issuer)
	if err != nil {
		return ctx, nil, oauth2.Config{}, fmt.Errorf("could not verify the identity provider discovery document")
	}
	var discovery struct {
		JWKS string `json:"jwks_uri"`
	}
	endpoints := provider.Endpoint()
	if provider.Claims(&discovery) != nil || !trustedIdentityURL(endpoints.AuthURL) ||
		!trustedIdentityURL(endpoints.TokenURL) || !trustedIdentityURL(discovery.JWKS) {
		return ctx, nil, oauth2.Config{}, fmt.Errorf("the login, token and signing key endpoints must use HTTPS")
	}
	if client != a.client {
		for _, address := range []string{endpoints.AuthURL, endpoints.TokenURL, discovery.JWKS} {
			endpoint, err := url.Parse(address)
			if err != nil || endpoint.Host != issuer.Host {
				return ctx, nil, oauth2.Config{}, fmt.Errorf("managed sign-in must use the recorded household issuer")
			}
		}
		endpoints.AuthStyle = oauth2.AuthStyleInParams
	}
	return ctx, provider, oauth2.Config{ClientID: link.ClientID, ClientSecret: link.ClientSecret,
		Endpoint: endpoints, RedirectURL: "http://" + host + "/auth/callback", Scopes: []string{oidc.ScopeOpenID}}, nil
}

func (a *identityAccess) start(w http.ResponseWriter, r *http.Request, host string, link identityLink, linking bool) error {
	return a.startIdentityFlow(w, r, host, link, linking, "")
}

func (a *identityAccess) startIdentityFlow(w http.ResponseWriter, r *http.Request, host string, link identityLink, linking bool, photosReview string) error {
	_, _, client, err := a.oidcProvider(r.Context(), link, host)
	if err != nil {
		return err
	}
	state, err := secret()
	if err != nil {
		return err
	}
	nonce, err := secret()
	if err != nil {
		return err
	}
	verifier := oauth2.GenerateVerifier()
	now := time.Now()
	a.mu.Lock()
	for k, flow := range a.flows {
		if !now.Before(flow.expires) {
			delete(a.flows, k)
		}
	}
	if len(a.flows) >= 32 {
		a.mu.Unlock()
		return fmt.Errorf("too many pending sign-in attempts")
	}
	var linkSession string
	if linking {
		cookie, err := r.Cookie("oikela_session")
		if err != nil || !a.canLink(cookie.Value, now) {
			a.mu.Unlock()
			return fmt.Errorf("sign in locally before linking your account")
		}
		linkSession = cookie.Value
	}
	returnTo := householdReturnRequest(r, linking, photosReview)
	a.flows[state] = identityFlow{linkSession: linkSession, link: link, linking: linking, nonce: nonce, verifier: verifier, expires: now.Add(30 * time.Minute), photosReview: photosReview, returnTo: returnTo}
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "oikela_oidc", Value: state, Path: "/auth/callback", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 30 * 60})
	opts := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
	if linking || photosReview != "" || (returnTo == "/home/access" && r.URL.Query().Get("fresh") == "1") {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "login"))
	}
	if photosReview != "" {
		client.Scopes = append(client.Scopes, "urn:zitadel:iam:org:project:id:zitadel:aud")
	}
	http.Redirect(w, r, client.AuthCodeURL(state, opts...), http.StatusSeeOther)
	return nil
}

// Caller holds a.mu. Recheck after the issuer round trip under the same
// lock that serializes sign-out and writing the administrator link.
func (a *identityAccess) canLink(id string, now time.Time) bool {
	session := a.sessions[id]
	return id != "" && session.method == "local recovery" && session.active(now)
}

func (a *identityAccess) finish(w http.ResponseWriter, r *http.Request, host, householdPath string, ownerReady func(), authorizePhotos func(string, string, identityLink) error) error {
	state, err := r.Cookie("oikela_oidc")
	if err != nil || !equal(state.Value, r.URL.Query().Get("state")) {
		return fmt.Errorf("the sign-in request did not match this browser")
	}
	a.mu.Lock()
	flow, ok := a.flows[state.Value]
	delete(a.flows, state.Value)
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "oikela_oidc", Path: "/auth/callback", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	code := r.URL.Query().Get("code")
	if !ok || !time.Now().Before(flow.expires) || code == "" {
		return fmt.Errorf("the sign-in request ended or expired")
	}
	ctx, provider, client, err := a.oidcProvider(r.Context(), flow.link, host)
	if err != nil {
		return err
	}
	token, err := client.Exchange(ctx, code, oauth2.VerifierOption(flow.verifier))
	if err != nil {
		return fmt.Errorf("the identity provider did not accept the sign-in")
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return fmt.Errorf("the identity provider did not return an ID token")
	}
	identity, err := provider.Verifier(&oidc.Config{ClientID: flow.link.ClientID}).Verify(ctx, raw)
	if err != nil || identity.Subject == "" || !equal(identity.Nonce, flow.nonce) {
		return fmt.Errorf("the ID token could not be verified for this sign-in")
	}
	var claims struct {
		AuthorizedParty string `json:"azp"`
	}
	if identity.Claims(&claims) != nil ||
		((len(identity.Audience) > 1 || claims.AuthorizedParty != "") && claims.AuthorizedParty != flow.link.ClientID) {
		return fmt.Errorf("the ID token was issued for a different application")
	}
	if flow.linking {
		if flow.link.Subject != "" && !equal(flow.link.Subject, identity.Subject) {
			return fmt.Errorf("sign in with the recorded household owner account")
		}
		a.mu.Lock()
		cookie, err := r.Cookie("oikela_session")
		if err != nil || !equal(cookie.Value, flow.linkSession) || !a.canLink(flow.linkSession, time.Now()) {
			a.mu.Unlock()
			return fmt.Errorf("your original sign-in ended. Sign in locally and start linking again")
		}
		current, readErr := a.record()
		if readErr != nil || current.Subject != "" {
			a.mu.Unlock()
			return fmt.Errorf("an administrator identity is already linked")
		}
		flow.link.Subject = identity.Subject
		data, err := json.Marshal(flow.link)
		if err == nil {
			err = atomicWrite(filepath.Join(a.controller.dir, oidcSettingsFile), data)
		}
		a.mu.Unlock()
		if err != nil {
			return fmt.Errorf("the administrator link could not be saved")
		}
	} else if !equal(flow.link.Subject, identity.Subject) {
		return fmt.Errorf("this identity has no Oikela administrator access")
	}
	if flow.photosReview != "" {
		current, err := a.record()
		if err != nil || current != flow.link || !a.isManagedOwner(current) || !token.Valid() || authorizePhotos == nil {
			return fmt.Errorf("Photos setup requires a fresh authorization from the recorded household owner")
		}
		if err := authorizePhotos(flow.photosReview, token.AccessToken, current); err != nil {
			return err
		}
		if err := a.signInAs(w, "OIDC", flow.link); err != nil {
			return err
		}
		http.Redirect(w, r, "/home/photos", http.StatusSeeOther)
		return nil
	}
	if err := a.signInAs(w, "OIDC", flow.link); err != nil {
		return err
	}
	destination := "/proxmox"
	if householdPath != "" && a.isManagedOwner(flow.link) {
		if ownerReady != nil && flow.linking {
			ownerReady()
		}
		destination = flow.householdDestination(householdPath)
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
	return nil
}

// A failed callback may show a fresh fixed-path retry only when the request
// still proves possession of this browser's pending server-side flow.
func (a *identityAccess) callbackReturn(r *http.Request) string {
	cookie, err := r.Cookie("oikela_oidc")
	if err != nil || !equal(cookie.Value, r.URL.Query().Get("state")) {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	flow, ok := a.flows[cookie.Value]
	if ok && time.Now().Before(flow.expires) && flow.returnTo == "/home/access" {
		return flow.returnTo
	}
	return ""
}

// Keep the post-login destination in the server-side OIDC state. Never use a
// caller-supplied URL for a redirect after authentication.
func householdReturnRequest(r *http.Request, linking bool, photosReview string) string {
	if !linking && photosReview == "" && r.URL.Path == "/auth/oidc" && r.URL.Query().Get("return_to") == "/home/access" {
		return "/home/access"
	}
	return ""
}

func (flow identityFlow) householdDestination(householdPath string) string {
	if householdPath == "/setup/welcome" && flow.returnTo == "/home/access" {
		return flow.returnTo
	}
	return householdPath
}

func renderIdentity(w http.ResponseWriter, mode, csrf, host, message string) {
	renderIdentityReturn(w, mode, csrf, host, message, "")
}

func renderIdentityReturn(w http.ResponseWriter, mode, csrf, host, message, returnTo string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = identityPage.Execute(w, struct {
		Mode, CSRF, Callback, Message, ReturnTo string
		Nav                                     adminNav
	}{mode, csrf, "http://" + host + "/auth/callback", message, returnTo, adminNav{"account", csrf, true}})
}

func (a *identityAccess) settings(w http.ResponseWriter, r *http.Request, host, csrf string, linked bool) {
	if r.Method == http.MethodGet {
		mode := "settings"
		if linked {
			mode = "linked"
		}
		renderIdentity(w, mode, csrf, host, "")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if r.Method != http.MethodPost || r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
		http.Error(w, "Invalid identity request", http.StatusForbidden)
		return
	}
	if linked {
		http.Error(w, "An administrator identity is already linked", http.StatusConflict)
		return
	}
	link := identityLink{Issuer: strings.TrimSpace(r.PostForm.Get("issuer")), ClientID: strings.TrimSpace(r.PostForm.Get("client_id")), ClientSecret: r.PostForm.Get("client_secret")}
	if err := a.start(w, r, host, link, true); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		renderIdentity(w, "settings", csrf, host, err.Error())
	}
}

func (c *Controller) recordAdministratorSignIn(method string, now time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	file, err := os.OpenFile(filepath.Join(c.dir, "administrator-access.jsonl"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return fmt.Errorf("invalid administrator audit file")
	}
	if err := json.NewEncoder(file).Encode(struct {
		At      time.Time `json:"at"`
		Account string    `json:"account"`
		Method  string    `json:"method"`
	}{now.UTC(), "admin", method}); err != nil {
		return err
	}
	return file.Sync()
}
