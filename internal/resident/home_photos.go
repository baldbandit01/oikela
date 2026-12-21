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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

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

// recordPhotos publishes progress and protection together only after the
// controller record is durable. A failed save latches p.fatal until reopen.
// Callers hold p.mu.
func (p *providerControl) recordPhotos(next homePhotosOperation, protection *householdProtection) error {
	previous, priorProtection := p.state.HomePhotos, p.state.HomeProtection
	p.state.HomePhotos, p.state.HomeProtection = &next, protection
	if err := p.save(); err != nil {
		p.state.HomePhotos, p.state.HomeProtection = previous, priorProtection
		return err
	}
	return nil
}

func photosBackupsInclude(op *homePhotosOperation, protection *householdProtection) bool {
	return op != nil && (op.Status == "ready" || op.Phase == "publish" &&
		protection != nil && protection.Receipt.SnapshotID != "" && op.Receipt.SnapshotID != "")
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
		p.finishOptionalPhotos(err)
	}()
	return nil
}

// finishOptionalPhotos runs under p.mu and records the retryable install stage.
func (p *providerControl) finishOptionalPhotos(err error) {
	p.running = false
	op := *p.state.HomePhotos
	op.Updated = time.Now().UTC()
	if err != nil {
		op.Status, op.Detail = "interrupted", err.Error()
	} else {
		op.Status, op.Phase, op.Detail = "waiting", "owner", "Sign in to Photos with your household account, then verify and protect it."
	}
	_ = p.recordPhotos(op, p.state.HomeProtection)
}

func (p *providerControl) installOptionalPhotos(ctx context.Context, job providerJob, home homeIntent, identity householdIdentity, token string) error {
	var certificate household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &certificate); err != nil || certificate.Domain != home.Domain {
		return fmt.Errorf("Photos needs verified HTTPS for its application address")
	}
	var clients household.Clients
	var err error
	if p.syntheticHomeRun.registerPhotos != nil {
		clients, err = p.syntheticHomeRun.registerPhotos(ctx, identity.Clients)
	} else {
		var client *http.Client
		client, err = household.IdentityClient(certificate, identity.Address)
		if err != nil {
			return err
		}
		registry := household.Registry{Client: client, Issuer: "https://auth." + home.Domain, Token: token}
		clients, err = registry.RegisterPhotos(ctx, job.Review.Plan.OperationID, home.Domain, identity.Clients, func(clients household.Clients) error {
			identity.Clients = clients
			data, err := json.Marshal(identity)
			if err != nil {
				return err
			}
			return atomicWrite(filepath.Join(p.dir, householdIdentityFile), data)
		})
	}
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
	if p.syntheticHomeRun.afterPhotos != nil {
		return p.syntheticHomeRun.afterPhotos(ctx)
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

// Exit 74 means the guest confirmed both core routes and the old served leaf
// after restoring the old files. Only then may a later core renewal discard
// the staged Photos leaf and issue for the still-current core names.
func (p *providerControl) reconcilePhotosCertificateFailure(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 74 {
		if removeErr := os.Remove(filepath.Join(p.dir, nextHomeCertificateFile)); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return fmt.Errorf("Photos setup paused, but the staged certificate could not be cleared for core renewal: %w", removeErr)
		}
	}
	return photosCertificateError(err)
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
		return household.Certificate{}, p.reconcilePhotosCertificateFailure(err)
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
	home, op := p.state.HomePreparation, p.state.HomePhotos
	if p.running || p.fatal != nil || p.ctx == nil || p.ctx.Err() != nil || p.credentials == nil || p.state.Job == nil ||
		p.state.HomeBackup == nil || p.state.HomeBackup.Phase != "verified" ||
		review == "" || !equal(review, photosReview(home)) || op == nil || op.Review != review ||
		(op.Phase != "owner" && op.Phase != "backup" && op.Phase != "publish") || op.Status == "running" {
		return fmt.Errorf("Photos is not ready for its access and protection check")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before protecting Photos")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		return fmt.Errorf("sign in with the permanent household owner account")
	}
	if op.Phase == "publish" {
		if !photosBackupsInclude(op, p.state.HomeProtection) {
			return fmt.Errorf("the verified Photos backup must be reconciled before publishing Photos")
		}
		next := *op
		next.Status, next.Detail, next.Updated = "running", "Finishing the Photos link in your home.", time.Now().UTC()
		if err := p.recordPhotos(next, p.state.HomeProtection); err != nil {
			return err
		}
		p.running = true
		job := *p.state.Job
		p.jobs.Add(1)
		go func() {
			defer p.jobs.Done()
			ctx, cancel := context.WithTimeout(p.ctx, 10*time.Minute)
			defer cancel()
			p.publishProtectedPhotos(ctx, job)
		}()
		return nil
	}
	verifier, err := access.controller.recoveryVerifier()
	if err != nil {
		return err
	}
	next := *op
	if next.CaptureID == "" {
		id, err := secret()
		if err != nil {
			return err
		}
		next.CaptureID = id[:24]
	}
	next.Status, next.Phase, next.Detail, next.Updated = "running", "backup", "Checking your Photos sign-in and restoring a backup with Photos.", time.Now().UTC()
	if err := p.recordPhotos(next, p.state.HomeProtection); err != nil {
		return err
	}
	p.running = true
	job, destination, id, domain := *p.state.Job, *p.state.HomeBackup, next.CaptureID, home.Plan.Home.Domain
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
		p.mu.Lock()
		now := time.Now().UTC()
		completed := *p.state.HomePhotos
		protection := p.state.HomeProtection
		completed.Updated = now
		if err != nil {
			p.running = false
			completed.Status, completed.Detail = "interrupted", err.Error()
			if errors.Is(err, errInvalidHouseholdArchive) {
				completed.CaptureID = ""
			}
			_ = p.recordPhotos(completed, protection)
			p.mu.Unlock()
			return
		} else {
			completed.Status, completed.Phase, completed.Detail, completed.Receipt = "running", "publish", "Photos sign-in and its restored backup are verified. Finishing the link in your home.", receipt
			protection = verifiedProtection(receipt, completed.Window, now)
		}
		err = p.recordPhotos(completed, protection)
		if err != nil {
			p.running = false
		}
		p.mu.Unlock()
		if err == nil {
			p.publishProtectedPhotos(ctx, job)
		}
	}()
	return nil
}

// publishProtectedPhotos is idempotent. The verified receipt is durable
// before the portal marker is published; a failed final save leaves a
// retryable publish phase whose backups still include Photos.
func (p *providerControl) publishProtectedPhotos(ctx context.Context, job providerJob) {
	err := p.pinProtectedPhotos(ctx, job)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.running = false
	next := *p.state.HomePhotos
	next.Updated = time.Now().UTC()
	if err != nil {
		next.Status, next.Detail = "interrupted", err.Error()
	} else {
		next.Status, next.Phase, next.Detail = "ready", "complete", "Photos sign-in and its restored backup are verified."
	}
	_ = p.recordPhotos(next, p.state.HomeProtection)
}

func (p *providerControl) pinProtectedPhotos(ctx context.Context, job providerJob) error {
	if p.syntheticHomeRun.pinPhotos != nil {
		return p.syntheticHomeRun.pinPhotos(ctx)
	}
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
	if review == "" || err != nil || !access.isManagedOwner(link) {
		http.NotFound(w, r)
		return
	}
	model := struct {
		Header                                  homeHeader
		Operation                               *homePhotosOperation
		CSRF, Review, URL, Error                string
		OwnerSession, ReviewExpired, SaveFailed bool
		RouteIssue                              bool
	}{Header: homeHeader{Name: home.Plan.Home.Name, Status: "ready"}, Operation: view.State.HomePhotos, CSRF: csrf, Review: review,
		URL: "https://photos." + home.Plan.Home.Domain, OwnerSession: method == "OIDC",
		RouteIssue: view.State.HomePhotos != nil && view.State.HomePhotos.Detail == errPhotosRoutesUnreadable.Error(), SaveFailed: view.SaveFailed}
	if model.SaveFailed {
		model.Operation = nil
		model.Error = "Oikela couldn’t save Photos progress. Ask the person who manages your home to check controller storage and restart Oikela."
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = setupCheckpoint.ExecuteTemplate(w, "home-photos", model)
		return
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil {
			http.Error(w, "Invalid Photos setup request", http.StatusForbidden)
			return
		}
		if method != "OIDC" || !equal(r.PostForm.Get("csrf"), csrf) || !equal(r.PostForm.Get("review"), review) {
			switch {
			case method != "OIDC":
				model.Error = "Sign in as the household owner to check Photos. This request didn’t start any work."
			case !equal(r.PostForm.Get("csrf"), csrf):
				model.Error = "This page expired. This request didn’t start any work."
			default:
				model.Error = "Your home changed since you opened this page. This request didn’t start any work."
			}
			model.ReviewExpired = true
			model.Operation = nil
			model.CSRF, model.Review = "", ""
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_ = setupCheckpoint.ExecuteTemplate(w, "home-photos", model)
			return
		}
		switch r.PostForm.Get("action") {
		case "install":
			if model.Operation != nil && (model.Operation.Phase != "install" || model.Operation.Status == "running") {
				model.Error = "Resume Photos from its recorded stage."
			} else if err := access.startIdentityFlow(w, r, host, link, false, review); err != nil {
				model.Error = err.Error()
			} else {
				return
			}
		case "protect":
			if err := p.protectOptionalPhotos(access, review); err != nil {
				model.Error = err.Error()
				if p.view("", nil).SaveFailed {
					model.Operation, model.SaveFailed = nil, true
					model.Error = "Oikela couldn’t save Photos progress. Ask the person who manages your home to check controller storage and restart Oikela."
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.WriteHeader(http.StatusServiceUnavailable)
					_ = setupCheckpoint.ExecuteTemplate(w, "home-photos", model)
					return
				}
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
