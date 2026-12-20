package household

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"oikela/brand"
	"oikela/internal/distribution"
)

const PortalPort = 17882

//go:embed portal.html
var portalHTML string

//go:embed portal.css
var portalCSS []byte
var portalPage = template.Must(template.New("household").Parse(portalHTML))

type PortalConfig struct {
	Domain, Address, Name, Owner, Subject, ClientID, ClientSecret, CA string
	ControllerOrigin                                                  string `json:",omitempty"`
	CoreOnly                                                          bool   `json:",omitempty"`
	SystemTrust                                                       bool   `json:",omitempty"`
}
type portalFlow struct {
	Nonce, Verifier string
	Expires         time.Time
}
type portal struct {
	proofDir    string
	config      PortalConfig
	client      *http.Client
	mu          sync.Mutex
	flows       map[string]portalFlow
	sessions    map[string]time.Time
	assets      http.Handler
	photosReady func() bool
	relayDevice func(netip.Addr) bool
}

func ServePortal(ctx context.Context, configPath string) error {
	info, err := os.Lstat(configPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0640 || info.Size() > 64<<10 {
		return fmt.Errorf("invalid private household portal configuration")
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	var cfg PortalConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if cfg.ControllerOrigin != "" && !validControllerOrigin(cfg.ControllerOrigin) && !researchPortalOrigin(cfg) {
		return fmt.Errorf("invalid local household controller origin")
	}
	if cfg.Name == "" || cfg.Owner == "" || !providerID.MatchString(cfg.Subject) || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return fmt.Errorf("the household portal has no recorded owner or sign-in client")
	}
	roots, err := householdRoots(cfg.SystemTrust, cfg.CA)
	if err != nil {
		return err
	}
	client, err := fixedServiceClient(cfg.Domain, cfg.Address, "auth."+cfg.Domain, roots)
	if err != nil {
		return err
	}
	assets, err := fs.Sub(brand.ControllerAssets, "dist")
	if err != nil {
		return err
	}
	p := &portal{proofDir: "/var/lib/oikela-home-portal", config: cfg, client: client, flows: map[string]portalFlow{}, sessions: map[string]time.Time{}, assets: http.StripPrefix("/brand/", http.FileServerFS(assets))}
	p.photosReady = func() bool {
		base := filepath.Dir(configPath)
		operation, operationErr := os.ReadFile(filepath.Join(base, "operation"))
		marker, markerErr := os.ReadFile(filepath.Join(base, "photos-ready"))
		return operationErr == nil && markerErr == nil && len(operation) == 25 && subtle.ConstantTimeCompare(operation, marker) == 1
	}
	p.relayDevice = func(peer netip.Addr) bool {
		values, err := os.ReadFile(filepath.Join(filepath.Dir(configPath), "relay-devices"))
		if err != nil || len(values) > 1024 {
			return false
		}
		for _, value := range strings.Fields(string(values)) {
			if value == peer.String() {
				return true
			}
		}
		return false
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", PortalPort))
	if err != nil {
		return err
	}
	server := &http.Server{Handler: p, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second}
	stopped := make(chan struct{})
	defer close(stopped)
	go func() {
		select {
		case <-ctx.Done():
			closing, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(closing)
		case <-stopped:
		}
	}()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func portalSecret() (string, error) {
	var buf [32]byte
	_, err := rand.Read(buf[:])
	return base64.RawURLEncoding.EncodeToString(buf[:]), err
}
func portalEqual(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func (p *portal) oauth(ctx context.Context) (context.Context, *oidc.Provider, oauth2.Config, error) {
	issuer := "https://auth." + p.config.Domain
	ctx = oidc.ClientContext(ctx, p.client)
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return ctx, nil, oauth2.Config{}, fmt.Errorf("Your home is online, but sign-in is unavailable. Wait a moment and try signing in again. If this continues, use recovery on the computer where you set up your home.")
	}
	endpoints := provider.Endpoint()
	var claims struct {
		JWKS string `json:"jwks_uri"`
	}
	if provider.Claims(&claims) != nil || !sameIssuerEndpoint(issuer, endpoints.AuthURL) || !sameIssuerEndpoint(issuer, endpoints.TokenURL) || !sameIssuerEndpoint(issuer, claims.JWKS) {
		return ctx, nil, oauth2.Config{}, fmt.Errorf("the household sign-in service returned an unexpected endpoint")
	}
	endpoints.AuthStyle = oauth2.AuthStyleInParams
	return ctx, provider, oauth2.Config{ClientID: p.config.ClientID, ClientSecret: p.config.ClientSecret, RedirectURL: "https://" + p.config.Domain + "/auth/callback", Endpoint: endpoints, Scopes: []string{oidc.ScopeOpenID}}, nil
}

func (p *portal) render(w http.ResponseWriter, loggedIn bool, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	origin := p.config.ControllerOrigin
	if origin == "" {
		origin = "http://127.0.0.1:18794"
	}
	_ = portalPage.Execute(w, portalView{
		Name: p.config.Name, Owner: p.config.Owner, Photos: "https://photos." + p.config.Domain, Error: message, Controller: origin, InstallerManagement: !researchPortalOrigin(p.config), SignedIn: loggedIn, CoreOnly: p.config.CoreOnly && (p.photosReady == nil || !p.photosReady()), Source: distribution.Available()})
}

type portalView struct {
	CSRF                                            string
	Name, Owner, Photos, Error, Controller          string
	SignedIn, CoreOnly, Source, InstallerManagement bool
}

// ServeControllerHome shares the portal layout, without transferring any
// portal cookies. The caller verifies the linked owner and finished setup.
func ServeControllerHome(w http.ResponseWriter, name, owner, domain, csrf string, photosReady bool) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = portalPage.Execute(w, portalView{Name: name, Owner: owner, Photos: "https://photos." + domain, CSRF: csrf, SignedIn: true, CoreOnly: !photosReady, Source: distribution.Available()})
}

func ServeHomeStyle(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(portalCSS)
}

func (p *portal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	if r.Host != p.config.Domain || r.Header.Get("X-Forwarded-Proto") != "https" {
		http.Error(w, "Use your household HTTPS address", http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case "/source.tar.gz":
		if !p.signedIn(r) {
			http.NotFound(w, r)
			return
		}
		distribution.ServeSource(w, r)
	case "/_health":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "/brand/css/tokens.css", "/brand/fonts/outfit.woff2", "/brand/fonts/dm-sans.woff2", "/brand/logos/horizontal-color.svg", "/brand/logos/horizontal-dark.svg":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p.assets.ServeHTTP(w, r)
	case "/home.css":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(portalCSS)
	case "/":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p.render(w, p.signedIn(r), "")
	case "/sign-in":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if p.signedIn(r) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if err := p.begin(w, r); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			p.render(w, false, err.Error())
		}
	case "/auth/callback":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := p.complete(w, r); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			p.render(w, false, err.Error())
		}
	case "/sign-out":
		if r.Method != http.MethodPost || r.Header.Get("Origin") != "https://"+p.config.Domain {
			http.Error(w, "Invalid sign-out request", http.StatusForbidden)
			return
		}
		if cookie, err := r.Cookie("__Host-oikela-home"); err == nil {
			p.mu.Lock()
			delete(p.sessions, cookie.Value)
			p.mu.Unlock()
		}
		http.SetCookie(w, &http.Cookie{Name: "__Host-oikela-home", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		http.NotFound(w, r)
	}
}

func (p *portal) signedIn(r *http.Request) bool {
	cookie, _ := r.Cookie("__Host-oikela-home")
	p.mu.Lock()
	defer p.mu.Unlock()
	return cookie != nil && time.Now().Before(p.sessions[cookie.Value])
}

func (p *portal) begin(w http.ResponseWriter, r *http.Request) error {
	_, _, client, err := p.oauth(r.Context())
	if err != nil {
		return err
	}
	state, err := portalSecret()
	if err != nil {
		return err
	}
	nonce, err := portalSecret()
	if err != nil {
		return err
	}
	verifier := oauth2.GenerateVerifier()
	now := time.Now()
	p.mu.Lock()
	for key, flow := range p.flows {
		if !now.Before(flow.Expires) {
			delete(p.flows, key)
		}
	}
	if len(p.flows) >= 32 {
		p.mu.Unlock()
		return fmt.Errorf("too many sign-in attempts; try again shortly")
	}
	p.flows[state] = portalFlow{nonce, verifier, now.Add(5 * time.Minute)}
	p.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "__Host-oikela-home-login", Value: state, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 300})
	http.Redirect(w, r, client.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), http.StatusSeeOther)
	return nil
}

func (p *portal) complete(w http.ResponseWriter, r *http.Request) error {
	cookie, err := r.Cookie("__Host-oikela-home-login")
	if err != nil || !portalEqual(cookie.Value, r.URL.Query().Get("state")) {
		return fmt.Errorf("this sign-in request does not match your browser")
	}
	p.mu.Lock()
	flow, ok := p.flows[cookie.Value]
	delete(p.flows, cookie.Value)
	p.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "__Host-oikela-home-login", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	code := r.URL.Query().Get("code")
	if !ok || !time.Now().Before(flow.Expires) || code == "" {
		return fmt.Errorf("this sign-in request ended or expired")
	}
	ctx, provider, client, err := p.oauth(r.Context())
	if err != nil {
		return err
	}
	token, err := client.Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return fmt.Errorf("the household sign-in could not be verified")
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := provider.Verifier(&oidc.Config{ClientID: p.config.ClientID}).Verify(ctx, raw)
	if err != nil || !portalEqual(id.Nonce, flow.Nonce) || !portalEqual(id.Subject, p.config.Subject) {
		return fmt.Errorf("this account does not have access to your household home")
	}
	var claims struct {
		AuthorizedParty string `json:"azp"`
	}
	if id.Claims(&claims) != nil || ((len(id.Audience) > 1 || claims.AuthorizedParty != "") && claims.AuthorizedParty != p.config.ClientID) {
		return fmt.Errorf("this sign-in could not be verified for your home")
	}
	if err := p.recordOwnerAccess(); err != nil {
		return fmt.Errorf("owner access could not be recorded")
	}
	// This optional evidence must never prevent normal owner sign-in.
	p.recordOwnerSource(r, time.Now().UTC())
	session, err := portalSecret()
	if err != nil {
		return err
	}
	now := time.Now()
	p.mu.Lock()
	for key, expiry := range p.sessions {
		if !now.Before(expiry) {
			delete(p.sessions, key)
		}
	}
	if len(p.sessions) >= 64 {
		p.mu.Unlock()
		return fmt.Errorf("too many household sessions")
	}
	p.sessions[session] = now.Add(8 * time.Hour)
	p.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "__Host-oikela-home", Value: session, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 8 * 3600})
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return nil
}

type OwnerSourceProof struct {
	Subject    string
	Address    netip.Addr
	VerifiedAt time.Time
}

func (p *portal) recordOwnerSource(r *http.Request, now time.Time) {
	proxy, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !proxy.Addr().IsLoopback() {
		return
	}
	// The loopback-only portal receives the canonical HTTPS request from
	// the private Traefik listener. Reject chained forwarded identities.
	values := r.Header.Values("X-Forwarded-For")
	if len(values) != 1 {
		return
	}
	peer, err := netip.ParseAddr(values[0])
	if err != nil || !peer.Is4() || !peer.IsPrivate() || p.relayDevice == nil || !p.relayDevice(peer) {
		return
	}
	directory := p.proofDir
	file, err := os.CreateTemp(directory, ".owner-source-")
	if err != nil {
		return
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(OwnerSourceProof{p.config.Subject, peer, now})
	syncErr, closeErr := file.Sync(), file.Close()
	if writeErr == nil && syncErr == nil && closeErr == nil {
		_ = os.Rename(file.Name(), filepath.Join(directory, "owner-source"))
	}
}

func (p *portal) recordOwnerAccess() error {
	directory := p.proofDir
	file, err := os.CreateTemp(directory, ".owner-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(p.config.Subject + "\n")
	syncErr, closeErr := file.Sync(), file.Close()
	if writeErr != nil || syncErr != nil || closeErr != nil {
		return fmt.Errorf("could not store owner access verification")
	}
	return os.Rename(file.Name(), filepath.Join(directory, "owner-verified"))
}
