package resident

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"oikela/internal/backup"
	"oikela/internal/dnsprovider"
	"oikela/internal/household"
	"oikela/internal/photos"
)

type homePhotosOperation struct {
	Review, Status, Phase, Detail, CaptureID string
	Updated                                  time.Time
	Window                                   captureWindow
	Receipt                                  backup.Receipt
}

func photosReview(op *homePreparation) string {
	if op == nil || !op.complete() || !op.Plan.CoreOnly {
		return ""
	}
	digest := sha256.Sum256([]byte(op.Plan.digest() + "\n" + photos.Version))
	return hex.EncodeToString(digest[:])
}

// recordPhotos runs under p.mu. Publish progress and protection together.
// A failed save can leave disk state uncertain, so p.save latches p.fatal
// until the controller reopens the record. Never advertise an unstarted
// worker or a newly verified backup in the meantime.
func (p *providerControl) recordPhotos(next homePhotosOperation, protection *householdProtection) error {
	previous, priorProtection := p.state.HomePhotos, p.state.HomeProtection
	p.state.HomePhotos, p.state.HomeProtection = &next, protection
	if err := p.save(); err != nil {
		p.state.HomePhotos, p.state.HomeProtection = previous, priorProtection
		if previous != nil && previous.Status == "running" {
			previous.Status, previous.Detail = "interrupted", "Oikela couldn’t save the latest Photos progress."
		}
		return err
	}
	return nil
}

func (p *providerControl) startHouseholdPhotos(review, token string, link identityLink) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	home := p.state.HomePreparation
	if p.running || p.fatal != nil || p.ctx == nil || p.ctx.Err() != nil || p.credentials == nil || p.state.Job == nil ||
		p.state.Job.Status != "ready" || review == "" || !equal(review, photosReview(home)) ||
		p.state.HomeBackup == nil || p.state.HomeBackup.Phase != "verified" {
		return fmt.Errorf("review this optional application after your home is ready")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before installing Photos")
	}
	var identity householdIdentity
	if err := readPrivateJSON(p.dir, householdIdentityFile, &identity); err != nil || identity.Domain != home.Plan.Home.Domain ||
		!identity.ProvisioningRetired || identity.Bootstrap.Activation != "" || link.Issuer != "https://auth."+identity.Domain ||
		link.Subject == "" || link.Subject != identity.Clients.Owner || link.ClientID != identity.Clients.ControllerID || token == "" {
		return fmt.Errorf("authorize Photos with the permanent household owner account")
	}
	op := homePhotosOperation{Review: review, Phase: "install"}
	if p.state.HomePhotos != nil {
		op = *p.state.HomePhotos
	}
	if op.Review != review || op.Phase != "install" || op.Status == "running" {
		return fmt.Errorf("resume the recorded Photos operation from its current stage")
	}
	op.Status, op.Detail, op.Updated = "running", "Installing Photos and connecting its own sign-in client.", time.Now().UTC()
	if err := p.recordPhotos(op, p.state.HomeProtection); err != nil {
		return err
	}
	p.running = true
	job, details := *p.state.Job, home.Plan.Home
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 30*time.Minute)
		defer cancel()
		err := p.installOptionalPhotos(ctx, job, details, identity, token)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.running = false
		op.Updated = time.Now().UTC()
		if err != nil {
			op.Status, op.Detail = "interrupted", err.Error()
		} else {
			op.Status, op.Phase, op.Detail = "waiting", "owner", "Sign in to Photos with your household account, then verify and protect it."
		}
		_ = p.recordPhotos(op, p.state.HomeProtection)
	}()
	return nil
}

func (p *providerControl) installOptionalPhotos(ctx context.Context, job providerJob, home homeIntent, identity householdIdentity, token string) error {
	var certificate household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &certificate); err != nil || certificate.Domain != home.Domain {
		return fmt.Errorf("Photos needs verified HTTPS for its application address")
	}
	client, err := household.IdentityClient(certificate, identity.Address)
	if err != nil {
		return err
	}
	registry := household.Registry{Client: client, Issuer: "https://auth." + home.Domain, Token: token}
	clients, err := registry.RegisterPhotos(ctx, job.Review.Plan.OperationID, home.Domain, identity.Clients, func(clients household.Clients) error {
		identity.Clients = clients
		data, err := json.Marshal(identity)
		if err != nil {
			return err
		}
		return atomicWrite(filepath.Join(p.dir, householdIdentityFile), data)
	})
	if err != nil {
		return fmt.Errorf("the household owner authorization could not register the Photos sign-in client: %w", err)
	}
	identity.Clients = clients
	if certificate.SystemTrust && !certificate.PhotosName {
		certificate, err = p.preparePhotosCertificate(ctx, job, certificate)
		if err != nil {
			return err
		}
	}
	if err := p.verifyGuest(ctx, job.Review.Plan, job.HostKey); err != nil {
		return err
	}
	if err := p.preparePhotos(ctx, job.Review.Plan, job.HostKey); err != nil {
		return err
	}
	if err := p.installPhotosAccess(ctx, job, home, identity, certificate, true); err != nil {
		return err
	}
	var binding dnsprovider.Binding
	if err := readPrivateJSON(p.dir, dnsCredentialsFile, &binding); err != nil || binding.Zone != home.Domain+"." {
		return fmt.Errorf("the reviewed private DNS credential is unavailable")
	}
	return binding.EnsureIPv4(ctx, "photos."+home.Domain, net.ParseIP(identity.Address))
}

func photosCertificateError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 75 {
		return errors.New("Photos setup paused. Oikela couldn’t confirm that your home and sign-in are back online. Check your home before trying again. If you can’t sign in, use recovery on your setup computer.")
	}
	return errors.New("Photos setup paused because Oikela couldn’t confirm a secure connection. Check that you can open your home and sign in, then resume Photos setup.")
}

func (p *providerControl) preparePhotosCertificate(ctx context.Context, job providerJob, current household.Certificate) (household.Certificate, error) {
	var staged household.Certificate
	if err := readPrivateJSON(p.dir, nextHomeCertificateFile, &staged); err != nil {
		return household.Certificate{}, err
	}
	if staged.Domain != "" && staged.Leaf != current.Leaf && !staged.PhotosName {
		if err := p.rotateHouseholdCertificate(ctx, job, current, false); err != nil {
			return household.Certificate{}, err
		}
		if err := readPrivateJSON(p.dir, householdCertificateFile, &current); err != nil {
			return household.Certificate{}, err
		}
	}
	if err := p.rotateHouseholdCertificate(ctx, job, current, true); err != nil {
		return household.Certificate{}, photosCertificateError(err)
	}
	var next household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &next); err != nil || !next.SystemTrust || !next.PhotosName || next.Domain != current.Domain {
		return household.Certificate{}, fmt.Errorf("the prepared Photos certificate could not be confirmed")
	}
	return next, nil
}

func (p *providerControl) protectOptionalPhotos(access *identityAccess, review string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	home, current := p.state.HomePreparation, p.state.HomePhotos
	if p.running || p.fatal != nil || p.ctx == nil || p.ctx.Err() != nil || p.credentials == nil || p.state.Job == nil ||
		p.state.HomeBackup == nil || p.state.HomeBackup.Phase != "verified" ||
		review == "" || !equal(review, photosReview(home)) || current == nil || current.Review != review ||
		(current.Phase != "owner" && current.Phase != "backup") || current.Status == "running" {
		return fmt.Errorf("Photos is not ready for its access and protection check")
	}
	op := *current
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before protecting Photos")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		return fmt.Errorf("sign in with the permanent household owner account")
	}
	verifier, err := access.controller.recoveryVerifier()
	if err != nil {
		return err
	}
	if op.CaptureID == "" {
		id, err := secret()
		if err != nil {
			return err
		}
		op.CaptureID = id[:24]
	}
	op.Status, op.Phase, op.Detail, op.Updated = "running", "backup", "Checking your Photos sign-in and restoring a backup with Photos.", time.Now().UTC()
	if err := p.recordPhotos(op, p.state.HomeProtection); err != nil {
		return err
	}
	p.running = true
	job, destination, id, domain := *p.state.Job, *p.state.HomeBackup, op.CaptureID, home.Plan.Home.Domain
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 45*time.Minute)
		defer cancel()
		err := p.verifyPhotosOwner(ctx, job.Review.Plan, job.HostKey, "owner@"+domain, link.Subject)
		var receipt backup.Receipt
		if err == nil {
			receipt, err = p.captureHousehold(ctx, job, destination, id, destination.ID, verifier, coreWithPhotosArchive)
		}
		if err == nil {
			err = p.pinProtectedPhotos(ctx, job)
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.running = false
		// The capture worker records its window on the shared operation.
		op = *p.state.HomePhotos
		protection := p.state.HomeProtection
		now := time.Now().UTC()
		op.Updated = now
		if err != nil {
			op.Status, op.Detail = "interrupted", err.Error()
			if errors.Is(err, errInvalidHouseholdArchive) {
				op.CaptureID = ""
			}
		} else {
			op.Status, op.Phase, op.Detail, op.Receipt = "ready", "complete", "Photos sign-in and its restored backup are verified.", receipt
			protection = verifiedProtection(receipt, op.Window, now)
		}
		_ = p.recordPhotos(op, protection)
	}()
	return nil
}

func (p *providerControl) pinProtectedPhotos(ctx context.Context, job providerJob) error {
	review, err := job.Review.Plan.Review()
	if err != nil || review.Digest != job.Review.Digest {
		return fmt.Errorf("Photos portal ownership could not be verified")
	}
	args, cleanup, err := p.guestSSH(job.Review.Plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	script := `set -euo pipefail
umask 077
cd /opt/oikela-home-portal
test "$(cat operation)" = "$OIKELA_WORKLOAD"
stage=$(mktemp .photos-ready.XXXXXXXX)
trap 'rm -f -- "$stage"' EXIT
printf '%s\n' "$OIKELA_WORKLOAD" >"$stage"
chown root:oikela-home "$stage"
chmod 0640 "$stage"
mv -T "$stage" photos-ready
`
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader("OIKELA_WORKLOAD='" + job.Review.Plan.OperationID + "'\n" + script)
	if err := command.Run(); err != nil {
		return fmt.Errorf("the protected Photos link could not be added to your home")
	}
	return nil
}

// Use the pinned guest connection after a controller restart, too. A sign-in
// by itself never requests management scope or starts an installation.
func (p *providerControl) confirmHomeOwner(w http.ResponseWriter, r *http.Request, a *identityAccess, v providerView, link identityLink, review string) (result error) {
	if err := r.Context().Err(); err != nil {
		return err
	}
	password := r.PostForm.Get("password")
	job, home := v.State.Job, v.State.HomePreparation
	if job == nil || home == nil || password == "" || !utf8.ValidString(password) || utf8.RuneCountInString(password) > 128 || r.Host != p.listenerHost {
		return household.ErrLogin
	}
	var id householdIdentity
	var cert household.Certificate
	addr, err := netip.ParsePrefix(job.Review.Plan.Address)
	if err != nil || readPrivateJSON(p.dir, householdIdentityFile, &id) != nil || !id.ProvisioningRetired || id.Bootstrap.Activation != "" || id.Address != addr.Addr().String() || id.Domain != home.Plan.Home.Domain ||
		link != (identityLink{Issuer: "https://auth." + id.Domain, ClientID: id.Clients.ControllerID, Subject: id.Clients.Owner}) ||
		readPrivateJSON(p.dir, householdCertificateFile, &cert) != nil || cert.Domain != id.Domain {
		return household.ErrLogin
	}
	cl, err := household.IdentityClient(cert, id.Address)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	// Transport and login helpers deliberately redact their errors. Preserve
	// cancellation for the UI without turning accepted work into a failure.
	defer func() {
		if result != nil && ctx.Err() != nil {
			result = ctx.Err()
		}
	}()
	token, err := p.householdServiceToken(ctx, job.Review.Plan, job.HostKey, true)
	if err != nil {
		return err
	}
	login := household.NewSetupLogin(cl, id.Domain, token)
	if err := login.Authenticate(ctx, link.Subject, "", password); err != nil {
		return err
	}
	return a.finishOwnerLogin(w, r.WithContext(ctx), link, false, login, review, p.startHouseholdPhotos)
}

func (p *providerControl) serveHouseholdPhotos(w http.ResponseWriter, r *http.Request, host, csrf, method string, access *identityAccess) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	home := view.State.HomePreparation
	review := photosReview(home)
	link, err := access.record()
	if review == "" || err != nil || !access.isManagedOwner(link) || host != p.listenerHost || r.Host != host {
		http.NotFound(w, r)
		return
	}
	model := struct {
		Header                               homeHeader
		Operation                            *homePhotosOperation
		CSRF, Review, URL, Error             string
		OwnerSession, Blocked, ReviewExpired bool
	}{Header: view.completedHeader(view.welcomeBackup(time.Now())), Operation: view.State.HomePhotos, CSRF: csrf, Review: review,
		URL: "https://photos." + home.Plan.Home.Domain, OwnerSession: method == "OIDC"}
	// A failed write requires reconciliation. Suppress stale progress and
	// fresh consent requests even on the POST that encountered the failure.
	showBlocked := func() bool {
		if !model.OwnerSession {
			return false
		}
		p.mu.Lock()
		blocked := p.fatal != nil
		p.mu.Unlock()
		if !blocked {
			return false
		}
		model.Operation, model.Blocked = nil, true
		model.Header.Status = "attention"
		model.Error = "Oikela couldn’t save progress. Reopen the controller and check Photos before trying again."
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = setupCheckpoint.ExecuteTemplate(w, "home-photos", model)
		return true
	}
	if showBlocked() {
		return
	}
	if !model.OwnerSession {
		model.Header = homeHeader{}
		model.Operation = nil
		model.Review, model.URL = "", ""
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil {
			http.Error(w, "Invalid Photos setup request", http.StatusForbidden)
			return
		}
		action := r.PostForm.Get("action")
		// A rejected POST must not auto-refresh or offer consent for a
		// different review. Read current progress through a new GET.
		switch {
		case !model.OwnerSession && action != "signin":
			model.Error = "Your session ended. Sign in to check Photos. This request didn’t start any work."
		case !equal(r.PostForm.Get("csrf"), csrf):
			model.Error = "This page expired. This request didn’t start any work."
			model.ReviewExpired = true
		case action != "signin" && !equal(r.PostForm.Get("review"), review):
			model.Error = "Your home changed since you opened this page. This request didn’t start any work."
			model.ReviewExpired = true
		}
		if model.Error != "" {
			model.Operation = nil
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_ = setupCheckpoint.ExecuteTemplate(w, "home-photos", model)
			return
		}
		switch action {
		case "signin":
			if model.OwnerSession {
				http.Redirect(w, r, "/home/photos", http.StatusSeeOther)
				return
			}
			if err := p.confirmHomeOwner(w, r, access, view, link, ""); errors.Is(err, household.ErrSignInUnavailable) {
				model.Error = household.ErrSignInUnavailable.Error()
			} else if err != nil {
				model.Error = "We couldn’t confirm your owner sign-in. Check your owner password and try again. If this continues, check that your home is online."
			} else {
				http.Redirect(w, r, "/home/photos", http.StatusSeeOther)
				return
			}
		case "install":
			if model.Operation != nil && (model.Operation.Phase != "install" || model.Operation.Status == "running") {
				http.Redirect(w, r, "/home/photos", http.StatusSeeOther)
				return
			}
			err := p.confirmHomeOwner(w, r, access, view, link, review)
			if err == nil {
				return
			}
			if showBlocked() {
				return
			}
			// A concurrent submission may have started the job while we were checking.
			model.Operation = p.view("", nil).State.HomePhotos
			if model.Operation != nil && (model.Operation.Phase != "install" || model.Operation.Status == "running") {
				http.Redirect(w, r, "/home/photos", http.StatusSeeOther)
				return
			}
			model.Error = "Photos installation didn’t start. Check your owner password and try again. If this continues, check that your home is online."
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				model.Error = "Authorization ended before installation started. Check your connection and try again."
			} else if errors.Is(err, household.ErrSignInUnavailable) {
				model.Error = "Photos installation didn’t start. " + household.ErrSignInUnavailable.Error()
			} else if errors.Is(err, household.ErrPolicy) {
				model.Error = "Photos installation didn’t start. Your sign-in settings require additional verification that this page can’t complete."
			}
		case "protect":
			if err := p.protectOptionalPhotos(access, review); err != nil {
				if showBlocked() {
					return
				}
				current := p.view("", nil).State.HomePhotos
				if current != nil && (current.Status == "running" || current.Status == "ready") {
					http.Redirect(w, r, "/home/photos", http.StatusSeeOther)
					return
				}
				model.Operation = current
				model.Error = "The protection check didn’t start. Reopen Photos to check progress and try again."
			} else {
				http.Redirect(w, r, "/home/photos", http.StatusSeeOther)
				return
			}
		default:
			http.Error(w, "Invalid Photos setup action", http.StatusBadRequest)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if model.Error != "" {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "home-photos", model)
}
