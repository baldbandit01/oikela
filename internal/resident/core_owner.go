package resident

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"time"
	"unicode/utf8"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"oikela/internal/household"
)

func (p *providerControl) resumingCoreSetup() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	op := p.state.HomePreparation
	return op != nil && op.Plan.CoreOnly && !op.complete()
}

var errReusedSetup = errors.New("Choose an owner password different from your temporary setup password.")

func needsOwner(op *homePreparation, method string) bool {
	if !op.Plan.CoreOnly {
		return false
	}
	if op.Status == "interrupted" {
		return op.Phase == "core-access"
	}
	return op.Status == "waiting" && (op.Phase == "owner-activation" || op.Phase == "access-verification" || op.Phase == "recovery" && method != "OIDC")
}

func (p *providerControl) coreOwner(w http.ResponseWriter, r *http.Request, host, csrf string, a *identityAccess, v providerView) {
	op := v.State.HomePreparation
	current, err := a.record()
	method := a.session(r)
	allowed := method == "local recovery" && op.Phase == "owner-activation"
	if current.Subject != "" {
		allowed = (method == "local recovery" || method == "OIDC") && a.isManagedOwner(current)
	}
	if err != nil || host != p.listenerHost || r.Host != controllerHost(host) || (a.researchOrigin != "" && (a.researchOrigin != host || r.TLS == nil)) || !allowed {
		http.Error(w, "Resume setup to confirm your owner account.", http.StatusForbidden)
		return
	}
	model := struct {
		Header                homeHeader
		Username, CSRF, Error string
		New                   bool
	}{homeHeader{Name: op.Plan.Home.Name, Status: "preparing"}, "owner@" + op.Plan.Home.Domain, csrf, "", current.Subject == ""}
	if op.Phase == "core-access" || op.Phase == "access-verification" {
		model.Error = "Oikela hasn’t finished checking access to your home. Your password is saved. Sign in to try the check again."
	}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != controllerOrigin(host) || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) || r.PostForm.Get("action") != "confirm-owner" {
			http.Error(w, "Invalid owner request", http.StatusForbidden)
			return
		}
		password := r.PostForm.Get("password")
		if password == "" || !utf8.ValidString(password) || utf8.RuneCountInString(password) > 128 || model.New && utf8.RuneCountInString(password) < 12 {
			model.Error = "Use at least 12 characters, including uppercase and lowercase letters, a number and a symbol."
		} else if model.New && !equal(password, r.PostForm.Get("confirm")) {
			model.Error = "Those passwords didn’t match. Enter the same password twice."
		} else if !p.ownerActivation.TryLock() {
			model.Error = "Your sign-in is already in progress. Wait a moment and refresh this page."
		} else {
			defer p.ownerActivation.Unlock()
			err := p.confirmCoreOwner(w, r, a, v, current, password)
			if err == nil {
				http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
				return
			}
			model.Error = household.ErrLogin.Error()
			if errors.Is(err, errReusedSetup) {
				model.Error = errReusedSetup.Error()
			} else if errors.Is(err, household.ErrSignInUnavailable) {
				model.Error = "Your setup is saved. Your home couldn’t check your password. Wait a moment and try again with the same password."
			} else if errors.Is(err, household.ErrPolicy) {
				model.Error = household.ErrPolicy.Error()
			}
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodPost && model.Error != "" {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "core-owner", model)
}

func (p *providerControl) confirmCoreOwner(w http.ResponseWriter, r *http.Request, a *identityAccess, v providerView, current identityLink, password string) error {
	op, job := v.State.HomePreparation, v.State.Job
	var state householdIdentity
	var cert household.Certificate
	if job == nil || readPrivateJSON(p.dir, householdIdentityFile, &state) != nil || state.ProvisioningRetired || state.Domain != op.Plan.Home.Domain || state.Clients.PortalID == "" || state.Clients.ControllerID == "" ||
		readPrivateJSON(p.dir, householdCertificateFile, &cert) != nil || cert.Domain != state.Domain {
		return household.ErrLogin
	}
	addr, err := netip.ParsePrefix(job.Review.Plan.Address)
	if err != nil || addr.Addr().String() != state.Address {
		return household.ErrLogin
	}
	link := state.controllerLink()
	linking := current.Subject == ""
	if !linking && current != link {
		return household.ErrLogin
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	cl, err := household.IdentityClient(cert, state.Address)
	if err != nil {
		return err
	}
	portal, err := household.ServiceClient(cert, state.Address, state.Domain)
	if err != nil {
		return err
	}
	token, err := p.householdServiceToken(ctx, job.Review.Plan, job.HostKey, true)
	if err != nil {
		return err
	}
	login := household.NewSetupLogin(cl, state.Domain, token)
	activation := ""
	if linking {
		activation = state.Bootstrap.Activation
		verifier, e := a.controller.recoveryVerifier()
		if e != nil {
			return e
		}
		if matchesRecoveryPassword(verifier, password) {
			return errReusedSetup
		}
	}
	if err := login.Authenticate(ctx, link.Subject, activation, password); err != nil {
		return err
	}
	check := func(ctx context.Context) error {
		return login.CheckPortal(ctx, portal, state.Domain, state.Clients.PortalID)
	}
	// Validate the controller identity before starting the portal. Preserve
	// the new owner cookie even if the next step needs a retry.
	if err := a.finishOwnerLogin(w, r, link, linking, login, "", nil); err != nil {
		return err
	}
	switch op.Phase {
	case "owner-activation", "core-access":
		return p.startCheckedAccess(a, check)
	case "access-verification":
		if err := check(ctx); err != nil {
			return err
		}
		return p.verifyHouseholdAccess(ctx, a)
	}
	return nil
}

// The authorization request and callback both stay on this stack. The
// controller still verifies the signed ID token and the original local session.
func (a *identityAccess) finishOwnerLogin(w http.ResponseWriter, r *http.Request, link identityLink, linking bool, login *household.SetupLogin, review string, authorize func(string, string, identityLink) error) error {
	_, _, client, err := a.oidcProvider(r.Context(), link, r.Host)
	if err != nil {
		return err
	}
	// Initial setup always needs the original session. After setup only a
	// sign-in without management scope can start from a signed-out browser.
	var session string
	if authorize == nil || review != "" {
		cookie, err := r.Cookie(a.cookieName("oikela_session"))
		if err != nil {
			return household.ErrLogin
		}
		session = cookie.Value
	}
	if review != "" {
		client.Scopes = append(client.Scopes, "urn:zitadel:iam:org:project:id:zitadel:aud")
	}
	state, err := secret()
	if err != nil {
		return err
	}
	nonce, err := secret()
	if err != nil {
		return err
	}
	flow := identityFlow{linkSession: session, photosReview: review, link: link, linking: linking, nonce: nonce, verifier: oauth2.GenerateVerifier()}
	address := client.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(flow.verifier), oauth2.SetAuthURLParam("prompt", "login"))
	cb, err := login.Authorize(r.Context(), address, link.ClientID, client.RedirectURL)
	if err != nil {
		return err
	}
	if authorize == nil && a.session(r) == "" {
		return household.ErrLogin
	}
	return a.completeIdentity(w, r, r.Host, "", nil, authorize, flow, cb.Query().Get("code"), false)
}

// Native setup uses an empty secret. A private HTTPS registration uses
// the saved confidential client for both activation and subsequent sign-ins.
func (state householdIdentity) controllerLink() identityLink {
	return identityLink{Issuer: "https://auth." + state.Domain, ClientID: state.Clients.ControllerID, ClientSecret: state.Clients.ControllerSecret, Subject: state.Clients.Owner}
}
