//go:build oikela_management_research

package resident

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"oikela/brand"
)

// This experiment has explicit research commands but no installer/service-unit,
// DNS, certificate issuance or firewall integration. The handler is excluded
// from the default product build.
const managementResearchFile = "management-research.json"

type managementResearchConfig struct {
	Origin, Leaf, Key, CA          string
	BindAddress                    string
	Access                         string
	AwayApproved                   bool
	ManagementID, ManagementSecret string
	InitialOwnerDigest             string
}

type managementResearch struct {
	origin, host, csrf             string
	link                           identityLink
	access                         *identityAccess
	provider                       *providerControl
	tls                            *tls.Config
	assets                         http.Handler
	home                           string
	verifier                       string
	bind                           string
	mu                             sync.Mutex
	bootstrap                      http.Handler
	managementID, managementSecret string
	ready                          bool
}

// Load a durable, separately trusted management endpoint for an already claimed
// home. An unlinked household identity can never bootstrap administrator access
// here. The existing installer/rescue listener retains its own access instance.
func newManagementResearch(c *Controller, p *providerControl) (*managementResearch, error) {
	var config managementResearchConfig
	if err := readPrivateJSON(c.dir, managementResearchFile, &config); err != nil {
		return nil, err
	}
	view := p.view("", nil)
	op := view.State.HomePreparation
	u, err := url.Parse(config.Origin)
	if err != nil {
		return nil, err
	}
	domain, ok := normalizeHomeDomain(strings.TrimPrefix(u.Hostname(), "manage."))
	if !ok || !researchManagementOrigin(domain, config.Origin) || (op != nil && op.Plan.Home.Domain != domain) {
		return nil, fmt.Errorf("management requires the exact recorded household HTTPS origin")
	}
	if err := validateResearchManagementAccess(config); err != nil {
		return nil, err
	}
	verifier, err := c.recoveryVerifier()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("preserve independent administrator recovery before enabling management")
	}
	access := newIdentityAccess(c)
	link, err := access.record()
	if err != nil || (op != nil && op.complete() && (link.Subject == "" || !trustedIdentityURL(link.Issuer) || link.ClientID == "" || verifier == "")) {
		return nil, fmt.Errorf("link the authorized administrator through independent setup first")
	}
	pair, err := tls.X509KeyPair([]byte(config.Leaf), []byte(config.Key))
	if err != nil {
		return nil, fmt.Errorf("invalid management certificate or key")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, err
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, err
	}
	// An explicit fixture CA exercises verification in isolated clients. This
	// does not qualify public trust or change any machine's trust store.
	if config.CA != "" && !roots.AppendCertsFromPEM([]byte(config.CA)) {
		return nil, fmt.Errorf("invalid explicit management research trust root")
	}
	intermediates := x509.NewCertPool()
	for _, der := range pair.Certificate[1:] {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, err
		}
		intermediates.AddCert(cert)
	}
	host := u.Host
	if _, err := leaf.Verify(x509.VerifyOptions{DNSName: u.Hostname(), Roots: roots, Intermediates: intermediates}); err != nil {
		return nil, fmt.Errorf("management certificate requires recovery: %w", err)
	}
	csrf, err := secret()
	if err != nil {
		return nil, err
	}
	access.researchOrigin = config.Origin
	access.researchClientPost = config.ManagementID != ""
	p.listenerHost = config.Origin
	assets, err := fs.Sub(brand.ControllerAssets, "dist")
	if err != nil {
		return nil, err
	}
	return &managementResearch{origin: config.Origin, host: host, csrf: csrf, link: link, access: access, provider: p,
		tls:    &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12},
		assets: http.StripPrefix("/brand/", http.FileServerFS(assets)), home: "https://" + domain, verifier: verifier,
		bind: config.BindAddress, managementID: config.ManagementID, managementSecret: config.ManagementSecret,
		ready:     op != nil && op.complete(),
		bootstrap: handlerWithIdentity(c, p, access, config.Origin, "", csrf, "", nil)}, nil
}

func (m *managementResearch) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	// No forwarding headers, network membership or portal cookies authorize
	// this listener. TLS terminates here; an untrusted Host cannot select trust.
	if r.TLS == nil || r.Host != m.host {
		http.Error(w, "Use the recorded management HTTPS address", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case "/brand/css/tokens.css", "/brand/fonts/outfit.woff2", "/brand/fonts/dm-sans.woff2", "/brand/logos/horizontal-color.svg", "/brand/logos/horizontal-dark.svg":
			m.assets.ServeHTTP(w, r)
			return
		}
	}
	view := m.provider.view("", nil)
	if view.State.Home != nil && "https://"+view.State.Home.Domain != m.home {
		http.Error(w, "The saved home does not match this secure address; use independent recovery", http.StatusServiceUnavailable)
		return
	}
	pair := r.URL.Path == "/auth/server-pair"
	if view.State.HomePreparation == nil || !view.State.HomePreparation.complete() {
		m.mu.Lock()
		wasReady := m.ready
		m.mu.Unlock()
		if wasReady {
			http.Error(w, "Setup state changed. Use independent recovery.", http.StatusServiceUnavailable)
			return
		}
		if pair || r.URL.Path == "/claim" {
			m.serveServerPair(w, r, false)
			return
		}
		m.bootstrap.ServeHTTP(w, r)
		return
	}
	current, err := m.access.record()
	verifier, recoveryErr := m.access.controller.recoveryVerifier()
	m.mu.Lock()
	if !m.ready && err == nil && current.Subject != "" && recoveryErr == nil {
		m.link, m.verifier = current, verifier
		m.ready = true
	}
	valid := m.ready && err == nil && current == m.link && recoveryErr == nil && verifier == m.verifier
	m.mu.Unlock()
	if !valid {
		// Restoring the recorded files must not revive queued sign-ins or
		// established sessions after an observed change. This listener has
		// its own access instance, independent of console recovery.
		m.access.mu.Lock()
		clear(m.access.sessions)
		clear(m.access.flows)
		m.access.mu.Unlock()
		http.Error(w, "Administrator authorization changed; use independent recovery", http.StatusServiceUnavailable)
		return
	}
	if pair {
		m.serveServerPair(w, r, true)
		return
	}
	// A polling Prepare page can outlive credential retirement. Send it
	// through the completed-home boundary without reopening setup handlers.
	if r.Method == http.MethodGet && (r.URL.Path == "/setup/prepare" || r.URL.Path == "/setup/resume") {
		http.Redirect(w, r, "/setup/welcome", http.StatusSeeOther)
		return
	}
	if r.URL.Path == "/home/access" {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if m.access.session(r) != "OIDC" {
			m.startOwner(w, r, current)
			return
		}
		op := view.State.HomePreparation
		if !m.access.isManagedOwner(current) || current.Issuer != "https://auth."+op.Plan.Home.Domain || "https://"+op.Plan.Home.Domain != m.home {
			http.Error(w, "Owner access could not be confirmed. Use independent recovery.", http.StatusForbidden)
			return
		}
		// No account changes or controller credentials on this listener.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = setupCheckpoint.ExecuteTemplate(w, "private-access-review", struct {
			Name, Owner, CSRF string
		}{op.Plan.Home.Name, op.Plan.Home.Owner, m.csrf})
		return
	}
	if r.URL.Path == "/home/photos/review" {
		if r.Method != http.MethodGet || photosReview(view.State.HomePreparation) == "" {
			http.NotFound(w, r)
			return
		}
		if m.access.session(r) != "OIDC" {
			m.startOwner(w, r, current)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		photos := view.State.HomePhotos
		_ = setupCheckpoint.ExecuteTemplate(w, "private-photos-review", struct {
			Header homeHeader
			Ready  bool
			URL    string
		}{view.completedHeader(view.welcomeBackup(time.Now())), photos != nil && photos.Status == "ready" && photos.Phase == "complete", "https://photos." + view.State.HomePreparation.Plan.Home.Domain})
		return
	}
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case "/direction-d.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			_, _ = w.Write(directionDCSS)
			return
		case "/auth/oidc":
			m.startOwner(w, r, current)
			return
		case "/auth/callback":
			if err := m.access.finish(w, r, "", "", nil); err != nil {
				http.Error(w, "This sign-in has no household administration authority", http.StatusForbidden)
			}
			return
		}
	}
	// A small allowlist keeps provider credentials, SSH, updates, linking,
	// recovery enrollment and all setup operations off the household route.
	switch r.URL.Path {
	case "/", "/proxmox", "/setup/welcome", "/home/protection", "/home/protection/recovery-receipt", "/auth/logout":
	default:
		http.NotFound(w, r)
		return
	}
	method := m.access.session(r)
	if method != "OIDC" && method != "server recovery" {
		if r.Method == http.MethodGet {
			if r.URL.Path == "/setup/welcome" {
				m.startOwner(w, r, current)
				return
			}
			http.Redirect(w, r, "/auth/oidc", http.StatusSeeOther)
		} else {
			http.Error(w, "Owner administrator sign-in required", http.StatusUnauthorized)
		}
		return
	}
	switch r.URL.Path {
	case "/setup/welcome":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		m.provider.serveHomeWelcome(w, r, m.access)
	case "/", "/proxmox":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		http.Redirect(w, r, "/home/protection", http.StatusSeeOther)
	case "/home/protection":
		m.provider.serveProtectionAtOrigin(w, r, m.origin, m.csrf, m.access)
	case "/home/protection/recovery-receipt":
		m.provider.serveRecoveryReceipt(w, r)
	case "/auth/logout":
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if r.Method != http.MethodPost || r.Header.Get("Origin") != m.origin || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), m.csrf) {
			http.Error(w, "Invalid sign-out request", http.StatusForbidden)
			return
		}
		m.access.logoutTo(w, r, "/")
	}
}

// Include endpoint identity and TLS material in protected captures when the
// experiment is enabled. Older archives still retain independent rescue.
func managementResearchRecoveryRecords(dir string) ([]string, error) {
	if _, err := os.Lstat(filepath.Join(dir, managementResearchFile)); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var config managementResearchConfig
	if err := readPrivateJSON(dir, managementResearchFile, &config); err != nil {
		return nil, err
	}
	return []string{managementResearchFile}, nil
}

func (m *managementResearch) startOwner(w http.ResponseWriter, r *http.Request, current identityLink) {
	login := current
	if m.managementID != "" {
		login.ClientID, login.ClientSecret = m.managementID, m.managementSecret
	}
	if err := m.access.start(w, r, "", login, false); err != nil {
		http.Error(w, "Owner sign-in unavailable. Use independent recovery if needed.", http.StatusServiceUnavailable)
	}
}
