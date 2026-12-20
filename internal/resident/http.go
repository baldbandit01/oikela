package resident

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/distribution"
	"oikela/internal/household"
)

//go:embed page.html
var htmlPage string
var page = adminTemplate("home", htmlPage)

//go:embed provider.html
var providerHTML string
var providerPage = adminTemplate("proxmox", providerHTML)

//go:embed navigation.html
var navigationHTML string

//go:embed navigation.css
var navigationCSS []byte

type adminNav struct {
	Current, CSRF string
	Provider      bool
}

func adminTemplate(name, body string) *template.Template {
	return template.Must(template.New(name).Parse(body + navigationHTML + guidedHTML))
}

//go:embed setup.css
var setupCSS []byte

//go:embed setup-secrets.js
var setupSecretsJS []byte

//go:embed setup-session.js
var setupSessionJS []byte

//go:embed password-visibility.js
var passwordVisibilityJS []byte

//go:embed photos-progress.js
var photosProgressJS []byte

//go:embed workload-progress.js
var workloadProgressJS []byte

func secret() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}
func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// Handler authenticates the disposable controller through its local recovery verifier.
func Handler(c *Controller, host, verifier, csrf, brand string, css []byte) http.Handler {
	return handlerWithProvider(c, nil, host, verifier, csrf, brand, css)
}

func handlerWithProvider(c *Controller, provider *providerControl, host, verifier, csrf, brand string, css []byte) http.Handler {
	return handlerWithIdentity(c, provider, newIdentityAccess(c), host, verifier, csrf, brand, css)
}

func handlerWithIdentity(c *Controller, provider *providerControl, identity *identityAccess, host, verifier, csrf, brand string, css []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if provider != nil && packagedVersion.MatchString(provider.version) {
			w.Header().Set("X-Oikela-Version", provider.version)
		}
		formTargets := "'self'"
		if r.URL.Path == "/setup/owner" && provider != nil && !provider.resumingCoreSetup() {
			var state householdIdentity
			if err := readPrivateJSON(provider.dir, householdIdentityFile, &state); err == nil {
				if domain, ok := normalizeHomeDomain(state.Domain); ok && domain == state.Domain {
					formTargets += " https://auth." + domain
				}
			}
		}
		policy := "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; form-action " + formTargets + "; base-uri 'none'; frame-ancestors 'none'"
		if r.URL.Path == "/home/photos" || r.URL.Path == "/home/access" || r.URL.Path == "/home" {
			policy += "; script-src 'self'"
		} else if r.URL.Path == "/claim" || r.URL.Path == "/setup" || r.URL.Path == "/proxmox" || strings.HasPrefix(r.URL.Path, "/proxmox/setup/") || strings.HasPrefix(r.URL.Path, "/setup/") {
			policy += "; script-src 'self'; connect-src 'self'"
		}
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Browser form submissions need their same-origin Origin header.
		// Keep referrers off cross-origin requests.
		w.Header().Set("Referrer-Policy", "same-origin")
		if r.Host != controllerHost(host) || (strings.HasPrefix(host, "https://") && r.TLS == nil) {
			if strings.HasPrefix(host, "https://") {
				http.Error(w, "Open the secure Oikela web address shown during setup.", http.StatusForbidden)
				return
			}
			http.Error(w, "Oikela setup is only available through the trusted installer connection. Reopen the exact browser address shown by your installer. If the connection has closed, restart the installer tunnel and try again.", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/claim" {
			w.Header().Set("X-Oikela-Controller", "resident")
		}
		if r.Method == http.MethodGet && r.URL.Path == "/preview.css" {
			w.Header().Set("Content-Type", "text/css")
			_, _ = w.Write(css)
			return
		}
		if r.Method == http.MethodGet {
			switch r.URL.Path {
			case "/home.css":
				household.ServeHomeStyle(w)
				return
			case "/password-visibility.js":
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
				_, _ = w.Write(passwordVisibilityJS)
				return
			case "/photos-progress.js":
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
				_, _ = w.Write(photosProgressJS)
				return
			case "/workload-progress.js":
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
				_, _ = w.Write(workloadProgressJS)
				return
			case "/setup-session.js":
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
				_, _ = w.Write(setupSessionJS)
				return
			case "/setup-secrets.js":
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
				_, _ = w.Write(setupSecretsJS)
				return
			case "/navigation.css":
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
				_, _ = w.Write(navigationCSS)
				return
			case "/setup.css":
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
				_, _ = w.Write(setupCSS)
				return
			case "/direction-d.css":
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
				_, _ = w.Write(directionDCSS)
				return
			case "/claim.css":
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
				_, _ = w.Write(claimCSS)
				return
			case "/brand/css/tokens.css", "/brand/fonts/outfit.woff2", "/brand/fonts/dm-sans.woff2",
				"/brand/logos/horizontal-color.svg", "/brand/logos/horizontal-dark.svg":
				http.ServeFile(w, r, filepath.Join(brand, r.URL.Path[len("/brand/"):]))
				return
			}
		}
		activeVerifier := verifier
		if activeVerifier == "" {
			var err error
			activeVerifier, err = c.recoveryVerifier()
			if errors.Is(err, os.ErrNotExist) {
				if r.URL.Path == "/claim" {
					c.serveClaim(w, r, host, identity)
				} else if r.Method == http.MethodGet {
					http.Redirect(w, r, "/claim", http.StatusSeeOther)
				} else {
					http.Error(w, "Claim the controller first", http.StatusUnauthorized)
				}
				return
			}
			if err != nil {
				http.Error(w, "Administrator state requires recovery", http.StatusServiceUnavailable)
				return
			}
		}
		if r.Method == http.MethodGet && r.URL.Path == "/claim" {
			destination := "/"
			if provider != nil {
				destination = provider.view("", nil).journeyPath()
			}
			http.Redirect(w, r, destination, http.StatusSeeOther)
			return
		}
		link, linkErr := identity.record()
		linked := linkErr == nil && link.Subject != ""
		if r.Method == http.MethodGet && r.URL.Path == "/auth/callback" {
			householdPath := ""
			var ownerReady func()
			if provider != nil {
				householdPath = provider.view("", nil).journeyPath()
				ownerReady = func() { _ = provider.startHomeAccess(identity) }
			}
			if err := identity.finish(w, r, host, householdPath, ownerReady); err != nil {
				w.WriteHeader(http.StatusForbidden)
				mode := "sign-in"
				if provider != nil && !linked {
					if op := provider.view("", nil).State.HomePreparation; op != nil && op.Phase == "owner-activation" {
						mode = "owner-retry"
					}
				}
				renderIdentity(w, mode, csrf, host, err.Error())
			}
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/auth/oidc" && linked {
			if provider != nil && provider.resumingCoreSetup() {
				http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
				return
			}
			if err := identity.start(w, r, host, link, false); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				renderIdentity(w, "sign-in", csrf, host, err.Error())
			}
			return
		}
		u, p, ok := r.BasicAuth()
		local := verifier != "" && ok && u == "admin" && matchesRecoveryPassword(activeVerifier, p)
		if r.URL.Path == "/auth/local" {
			recoveryMode := "local"
			if provider != nil {
				if op := provider.view("", nil).State.HomePreparation; op != nil && op.complete() {
					recoveryMode = "local-recovery"
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			switch r.Method {
			case http.MethodGet:
				message := ""
				if r.URL.Query().Get("changed") == "1" {
					message = "Recovery password updated. Sign in with your new password."
				}
				renderIdentity(w, recoveryMode, csrf, host, message)
			case http.MethodPost:
				r.Body = http.MaxBytesReader(w, r.Body, 4096)
				if r.Header.Get("Origin") != controllerOrigin(host) || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
					w.WriteHeader(http.StatusForbidden)
					renderIdentity(w, recoveryMode, csrf, host, "Reload the sign-in page and try again.")
					return
				}
				if err := identity.localSignIn(w, verifier, r.PostForm.Get("password")); err != nil {
					if errors.Is(err, errRecoveryPassword) {
						w.WriteHeader(http.StatusUnauthorized)
						renderIdentity(w, recoveryMode, csrf, host, "That recovery password did not match.")
					} else {
						http.Error(w, "Could not open a local recovery session", http.StatusServiceUnavailable)
					}
					return
				}
				destination := "/auth/settings"
				if provider != nil {
					destination = provider.view("", nil).journeyPath()
				}
				http.Redirect(w, r, destination, http.StatusSeeOther)
			default:
				w.Header().Set("Allow", "GET, POST")
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}
		if r.URL.Path == "/auth/session-status" {
			switch r.Method {
			case http.MethodGet:
			case http.MethodPost:
				r.Body = http.MaxBytesReader(w, r.Body, 1024)
				if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || r.PostForm.Get("action") != "continue" || !equal(r.PostForm.Get("csrf"), csrf) {
					http.Error(w, "Invalid session request", http.StatusForbidden)
					return
				}
			default:
				w.Header().Set("Allow", "GET, POST")
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			status := identity.setupSessionStatus(r, r.Method == http.MethodPost)
			w.Header().Set("Content-Type", "application/json")
			if status.RemainingSeconds == 0 {
				w.WriteHeader(http.StatusUnauthorized)
			}
			_ = json.NewEncoder(w).Encode(status)
			return
		}
		method := identity.session(r)
		if r.URL.Path == "/setup/recovery-check" && provider != nil {
			provider.serveHomeRecovery(w, r, host, csrf, method, identity, true)
			return
		}
		if r.URL.Path == "/home/photos" && provider != nil {
			provider.serveHouseholdPhotos(w, r, host, csrf, method, identity)
			return
		}
		if provider != nil {
			switch r.URL.Path {
			case "/home/access", "/home", "/setup/welcome", "/auth/password", "/auth/settings":
				if provider.handleOwnerAccess(w, r, host, csrf, method, identity, link) {
					return
				}
			}
		}
		if method == "" && (!local || linked) {
			if r.Method == http.MethodGet {
				if linked && provider != nil && provider.resumingCoreSetup() {
					renderIdentity(w, "local", csrf, host, "")
				} else if linked {
					renderIdentity(w, "sign-in", csrf, host, "")
				} else {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.WriteHeader(http.StatusUnauthorized)
					renderIdentity(w, "local", csrf, host, "")
				}
				return
			}
			http.Error(w, "Administrator authentication required", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/home" && r.Method == "GET" && provider != nil {
			view := provider.view("", nil)
			op := view.State.HomePreparation
			if op == nil || !op.Plan.CoreOnly || !op.complete() {
				http.Redirect(w, r, view.journeyPath(), http.StatusSeeOther)
				return
			}
			if method != "OIDC" || !identity.isManagedOwner(link) {
				http.Error(w, "Sign in with your owner account to open your home.", http.StatusForbidden)
				return
			}
			photos := view.State.HomePhotos
			household.ServeControllerHome(w, op.Plan.Home.Name, op.Plan.Home.Owner, op.Plan.Home.Domain, csrf, photos != nil && photos.Status == "ready")
			return
		}
		if r.URL.Path == "/auth/source.tar.gz" {
			distribution.ServeSource(w, r)
			return
		}
		if r.URL.Path == "/auth/updates" && provider != nil {
			provider.updates(w, r, host, csrf, method != "")
			return
		}
		if r.URL.Path == "/auth/ssh" {
			c.operatorAccess(w, r, host, csrf, provider != nil, method != "")
			return
		}
		homeOwner := false
		if provider != nil && method == "OIDC" && (r.URL.Path == "/auth/settings" || r.URL.Path == "/auth/password") {
			op := provider.view("", nil).State.HomePreparation
			homeOwner = op != nil && op.Plan.CoreOnly && op.complete() && identity.isManagedOwner(link)
		}
		if r.URL.Path == "/auth/password" {
			mode := "password"
			if homeOwner {
				mode = "home-password"
			}
			if provider != nil {
				if operation := provider.view("", nil).State.HomePreparation; operation != nil && operation.Status != "complete" && (operation.Phase == "recovery" || operation.Phase == "backup" || operation.Phase == "retiring") {
					http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
					return
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			switch r.Method {
			case http.MethodGet:
				renderIdentity(w, mode, csrf, host, "")
			case http.MethodPost:
				r.Body = http.MaxBytesReader(w, r.Body, 8192)
				if method == "" || verifier != "" || r.Header.Get("Origin") != controllerOrigin(host) ||
					r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
					http.Error(w, "Invalid password change request", http.StatusForbidden)
					return
				}
				if err := identity.changeRecoveryPassword(r.PostForm.Get("current"), r.PostForm.Get("password"), r.PostForm.Get("confirm")); err != nil {
					w.WriteHeader(http.StatusBadRequest)
					renderIdentity(w, mode, csrf, host, err.Error())
					return
				}
				if homeOwner {
					identity.setRecoveryNotice(w)
					identity.logoutTo(w, r, "/home/access")
					return
				}
				identity.logoutTo(w, r, "/auth/local?changed=1")
			default:
				w.Header().Set("Allow", "GET, POST")
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}
		if r.URL.Path == "/auth/settings" {
			if homeOwner && r.Method == http.MethodGet {
				renderIdentity(w, "home-linked", csrf, host, "")
				return
			}
			identity.settings(w, r, host, csrf, linked)
			return
		}
		if r.URL.Path == "/auth/logout" && r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, 1024)
			if r.Header.Get("Origin") != controllerOrigin(host) || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
				http.Error(w, "Invalid sign-out request", http.StatusForbidden)
				return
			}
			identity.logout(w, r)
			return
		}
		if r.URL.Path == "/proxmox/events" && provider != nil {
			if r.Method != http.MethodGet || method == "" {
				http.Error(w, "Browser session required", http.StatusForbidden)
				return
			}
			provider.streamWorkload(w, r, func() bool { return identity.session(r) != "" })
			return
		}
		if r.URL.Path == "/setup/owner" && provider != nil {
			provider.serveHomeOwner(w, r, host, csrf, method, identity)
			return
		}
		if r.URL.Path == "/setup/recovery" && provider != nil {
			provider.serveHomeRecovery(w, r, host, csrf, method, identity, false)
			return
		}
		if r.URL.Path == "/setup/household-ca" && provider != nil {
			provider.serveHouseholdCA(w, r)
			return
		}
		if r.URL.Path == "/setup/prepare" && provider != nil {
			provider.serveHomePrepare(w, r, host, csrf, identity)
			return
		}
		if r.URL.Path == "/setup/welcome" && provider != nil {
			provider.serveHomeWelcome(w, r, identity)
			return
		}
		if r.URL.Path == "/home/photos/service" && provider != nil {
			provider.servePhotoControl(w, r, host, csrf, identity)
			return
		}
		if r.URL.Path == "/home/remote" && provider != nil {
			provider.servePrivateRelay(w, r, host, csrf, method, identity)
			return
		}
		if r.URL.Path == "/home/protection/recovery-receipt" && provider != nil {
			if method == "" {
				http.Error(w, "Browser session required", http.StatusForbidden)
				return
			}
			provider.serveRecoveryReceipt(w, r)
			return
		}
		if r.URL.Path == "/home/protection" && provider != nil {
			provider.serveProtection(w, r, host, csrf, identity)
			return
		}
		if r.URL.Path == "/setup/storage" && provider != nil {
			provider.serveHomeStorage(w, r, host, csrf)
			return
		}
		if r.URL.Path == "/setup/home" && provider != nil {
			provider.serveHomeSetup(w, r, host, csrf)
			return
		}
		if r.URL.Path == "/setup/resume" && provider != nil && r.Method == http.MethodGet {
			http.Redirect(w, r, provider.view("", nil).journeyPath(), http.StatusSeeOther)
			return
		}
		if r.URL.Path == "/setup" && provider != nil {
			provider.serveGuidedSetup(w, r, host, csrf)
			return
		}
		if (r.URL.Path == "/proxmox" || strings.HasPrefix(r.URL.Path, "/proxmox/setup/")) && provider != nil {
			model := struct {
				Provider providerView
				CSRF     string
				Nav      adminNav
				Guided   bool
			}{CSRF: csrf, Nav: adminNav{"proxmox", csrf, true}, Guided: r.URL.Path != "/proxmox"}
			switch r.Method {
			case http.MethodPost:
				if r.Header.Get("Origin") != controllerOrigin(host) {
					http.Error(w, "Origin not accepted", http.StatusForbidden)
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
				if err := r.ParseForm(); err != nil || !equal(r.PostForm.Get("csrf"), csrf) {
					http.Error(w, "Invalid request", http.StatusForbidden)
					return
				}
				err := provider.action(r.Context(), r.PostForm)
				if err == nil {
					destination := provider.view("", nil).SetupPath()
					if action := r.PostForm.Get("action"); action == "enroll" || action == "recover-enrollment" {
						destination = "/setup"
					}
					http.Redirect(w, r, destination, http.StatusSeeOther)
					return
				}
				model.Provider = provider.view(err.Error(), r.PostForm)
				if r.PostForm.Get("action") == "enroll" && model.Provider.State.EnrollmentPending && model.Provider.State.EnrollmentError != "" {
					http.Redirect(w, r, model.Provider.SetupPath(), http.StatusSeeOther)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusConflict)
			case http.MethodGet:
				model.Provider = provider.view("", nil)
				if r.URL.Path != "/proxmox" && r.URL.Path != model.Provider.SetupPath() {
					http.Redirect(w, r, model.Provider.SetupPath(), http.StatusSeeOther)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
			default:
				w.Header().Set("Allow", "GET, POST")
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}
			_ = providerPage.Execute(w, model)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/action" {
			if r.Header.Get("Origin") != controllerOrigin(host) {
				http.Error(w, "Origin not accepted", 403)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			if err := r.ParseForm(); err != nil || !equal(r.PostForm.Get("csrf"), csrf) {
				http.Error(w, "Invalid request", 403)
				return
			}
			_, err := c.Act(r.PostForm.Get("action"), r.PostForm.Get("reviewed"))
			if err != nil {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(409)
				_ = page.Execute(w, struct {
					View            View
					CSRF, Error     string
					ProviderEnabled bool
					Nav             adminNav
					UpdateAvailable string
				}{c.View(), csrf, "The action could not be confirmed. Review the observed state and operation history.", provider != nil, adminNav{"home", csrf, provider != nil}, ""})
				return
			}
			http.Redirect(w, r, "/", 303)
			return
		}
		if r.Method != "GET" {
			w.Header().Set("Allow", "GET")
			http.Error(w, "Method not allowed", 405)
			return
		}
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			available := ""
			if provider != nil {
				available = provider.availableUpdate()
			}
			_ = page.Execute(w, struct {
				View            View
				CSRF, Error     string
				ProviderEnabled bool
				Nav             adminNav
				UpdateAvailable string
			}{c.View(), csrf, "", provider != nil, adminNav{"home", csrf, provider != nil}, available})
		case "/api/state":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(c.View())
		default:
			http.NotFound(w, r)
		}
	})
}

func Serve(ctx context.Context, c *Controller, port int, brand string, css []byte, version string) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid port")
	}
	if _, err := c.recoveryVerifier(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	csrf, err := secret()
	if err != nil {
		return err
	}
	provider, err := openProvider(c.dir)
	if err != nil {
		return err
	}
	provider.version = version
	if stableVersion.MatchString(version) {
		go dailyReleaseChecks(provider.ctx, c.dir)
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		provider.cancel()
		return err
	}
	host := listener.Addr().String()
	provider.listenerHost = host
	access := newIdentityAccess(c)
	scheduleDone := make(chan struct{})
	go func() { defer close(scheduleDone); provider.backupSchedule(access) }()
	defer func() { provider.cancel(); <-scheduleDone; provider.jobs.Wait() }()
	server := &http.Server{Handler: handlerWithIdentity(c, provider, access, host, "", csrf, brand, css), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 30 * time.Second}
	fmt.Printf("Local disposable controller: http://%s/ (local administrator: admin)\n", host)
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		select {
		case <-ctx.Done():
			provider.cancel()
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdown)
		case <-done:
		}
	}()
	defer func() { close(done); <-stopped }()
	if err := server.Serve(listener); err != http.ErrServerClosed {
		return err
	}
	return nil
}
