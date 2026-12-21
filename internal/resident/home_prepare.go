package resident

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
	"oikela/internal/photos"
	"oikela/internal/proxmox"
)

type homePreparationPlan struct {
	Home                                          homeIntent
	WorkloadDigest, DNSOperation, BackupOperation string
	PhotosVersion                                 string
	CoreOnly                                      bool `json:",omitempty"`
	MemoryMiB, DiskGiB                            int
}

func (plan homePreparationPlan) archiveProfile() householdArchiveProfile {
	if plan.CoreOnly {
		return coreOnlyArchive
	}
	return legacyPhotosArchive
}

func (plan homePreparationPlan) digest() string {
	data, _ := json.Marshal(plan)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

type homePreparation struct {
	Plan                                                 homePreparationPlan
	Status, Phase, Detail                                string
	Issue                                                string `json:",omitempty"`
	Updated                                              time.Time
	CaptureID                                            string `json:",omitempty"`
	Window                                               captureWindow
	Receipt                                              backup.Receipt `json:",omitempty"`
	BackupVerifiedAt                                     time.Time      `json:",omitempty"`
	AccessVerifiedAt, RecoveryVerifiedAt, SetupRetiredAt time.Time
}

func (op homePreparation) complete() bool {
	if op.Status != "complete" || op.Phase != "complete" || op.Receipt.SnapshotID == "" || op.Receipt.SHA256 == "" || op.BackupVerifiedAt.IsZero() {
		return false
	}
	return !op.Plan.CoreOnly || (!op.AccessVerifiedAt.IsZero() && !op.RecoveryVerifiedAt.IsZero() && !op.SetupRetiredAt.IsZero())
}

func (v providerView) preparationPlan() (homePreparationPlan, bool) {
	if !v.environmentVerified() || v.State.Home == nil || v.State.HomeDNS == nil || v.State.HomeBackup == nil ||
		v.State.HomeDNS.Phase != "verified" || v.State.HomeDNS.Domain != v.State.Home.Domain || v.State.HomeBackup.Phase != "verified" ||
		v.State.Home.PrimaryStorage != v.Target.DiskStorage || v.State.Home.Access != "private" {
		return homePreparationPlan{}, false
	}
	plan := homePreparationPlan{Home: *v.State.Home, WorkloadDigest: v.State.Job.Review.Digest, DNSOperation: v.State.HomeDNS.VerifiedAt.Format(time.RFC3339Nano),
		BackupOperation: v.State.HomeBackup.ID, PhotosVersion: photos.Version, MemoryMiB: proxmox.HomeMemoryMiB, DiskGiB: proxmox.HomeDiskGiB}
	// Existing in-flight and completed plans keep their exact digest and
	// legacy application contract. Fresh homes explicitly select core only.
	if v.State.HomePreparation == nil || v.State.HomePreparation.Plan.CoreOnly {
		plan.CoreOnly, plan.PhotosVersion = true, ""
	}
	return plan, true
}

func (p *providerControl) startHomePreparation(ctx context.Context, form url.Values) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fatal != nil || p.running || p.ctx == nil || p.ctx.Err() != nil {
		return fmt.Errorf("wait for Oikela to finish its current work")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before preparing your home")
	}
	if p.credentials == nil {
		return fmt.Errorf("connect your hardware first")
	}
	view := providerView{Target: &p.credentials.Target, State: p.state}
	plan, ok := view.preparationPlan()
	if !ok || !equal(form.Get("digest"), plan.digest()) {
		return fmt.Errorf("review your current home choices before starting preparation")
	}
	operation := p.state.HomePreparation
	if operation == nil {
		if form.Get("action") != "prepare" {
			return fmt.Errorf("review your home before starting preparation")
		}
		storage, err := p.primaryStorageLocked(ctx)
		if err != nil || !storage.Eligible("images", 6<<30) {
			return fmt.Errorf("there is insufficient free space to prepare your home")
		}
		operation = &homePreparation{Plan: plan, Phase: "resources"}
		p.state.HomePreparation = operation
	} else if operation.Plan.digest() != plan.digest() || (operation.Status != "interrupted" && operation.Status != "waiting") ||
		(operation.Phase != "resources" && operation.Phase != "applications" && operation.Phase != "identity" && operation.Phase != "owner") || form.Get("action") != "retry" {
		return fmt.Errorf("this preparation is already recorded; review its current status")
	}
	operation.Status, operation.Detail, operation.Issue, operation.Updated = "running", "", "", time.Now().UTC()
	if err := p.save(); err != nil {
		return err
	}
	p.running = true
	workload := p.state.Job.Review
	hostKey := p.state.Job.HostKey
	startingPhase := operation.Phase
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 30*time.Minute)
		defer cancel()
		var err error
		if p.syntheticHomeRun.resources != nil {
			err = p.syntheticHomeRun.resources(ctx)
		} else {
			_, client, prepareErr := p.credentials.clients(ctx)
			err = prepareErr
			if err == nil {
				err = client.PrepareHomeResources(ctx, workload.Plan, workload.Digest)
			}
		}
		if err == nil {
			err = p.verifyGuest(ctx, workload.Plan, hostKey)
		}
		if err == nil && !plan.CoreOnly && (startingPhase == "resources" || startingPhase == "applications") {
			p.mu.Lock()
			operation.Phase, operation.Detail, operation.Updated = "applications", "Installing the reviewed Photos application.", time.Now().UTC()
			err = p.save()
			p.mu.Unlock()
		}
		if err == nil && !plan.CoreOnly && (startingPhase == "resources" || startingPhase == "applications") {
			err = p.preparePhotos(ctx, workload.Plan, hostKey)
		}
		if err == nil && plan.CoreOnly {
			err = p.prepareCoreRuntime(ctx, workload.Plan, hostKey)
		}
		if err == nil {
			p.mu.Lock()
			operation.Phase, operation.Detail, operation.Updated = "identity", "Preparing household sign-in and its private address.", time.Now().UTC()
			err = p.save()
			p.mu.Unlock()
		}
		if err == nil {
			if p.syntheticHomeRun.identity != nil {
				err = p.syntheticHomeRun.identity(ctx)
			} else {
				err = p.prepareHomeIdentity(ctx, workload.Plan, hostKey, plan.Home, plan.CoreOnly)
			}
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.finishHomePreparation(operation, plan, err)
	}()
	return nil
}

// finishHomePreparation runs under p.mu and persists the observed result before
// the owner can resume an interrupted stage.
func (p *providerControl) finishHomePreparation(operation *homePreparation, plan homePreparationPlan, err error) {
	p.running = false
	operation.Status, operation.Detail = "interrupted", "Oikela could not complete this preparation step. Check the activity details and retry."
	if err == nil {
		operation.Status, operation.Phase, operation.Detail = "waiting", "owner-activation", "Household sign-in is installed. Activate the owner account to continue."
		if !plan.CoreOnly {
			operation.Detail = "Photos and household sign-in are installed. Activate the owner account to continue."
		}
	} else {
		if errors.Is(err, errPhotosRoutesUnreadable) {
			operation.Issue = "photos-routes"
		}
		operation.Detail += " " + err.Error()
	}
	operation.Updated = time.Now().UTC()
	_ = p.save()
}

func (p *providerControl) prepareCoreRuntime(ctx context.Context, plan proxmox.WorkloadPlan, hostKey string) error {
	script, err := household.PrepareRuntimeScript(plan.OperationID)
	if err != nil {
		return err
	}
	args, cleanup, err := p.guestSSH(plan, hostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader(script)
	if err := command.Run(); err != nil {
		return fmt.Errorf("the shared household runtime could not be prepared: %w", err)
	}
	return nil
}

func (p *providerControl) preparePhotos(ctx context.Context, plan proxmox.WorkloadPlan, hostKey string) error {
	script, err := photos.PrepareScript(plan.OperationID)
	if err != nil {
		return err
	}
	args, cleanup, err := p.guestSSH(plan, hostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader(script)
	var stderr photosStderr
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return photosGuestError(photosRouteResult(err, stderr.marked), "the Photos installation did not confirm a healthy application")
	}
	return nil
}

func (p *providerControl) serveHomePrepare(w http.ResponseWriter, r *http.Request, host, csrf string, access *identityAccess) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	if view.State.HomePreparation != nil && view.State.HomePreparation.complete() {
		http.Redirect(w, r, "/setup/welcome", http.StatusSeeOther)
		return
	}
	plan, ok := view.preparationPlan()
	if !ok {
		http.Redirect(w, r, "/setup/storage", http.StatusSeeOther)
		return
	}
	var message string
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
			http.Error(w, "Invalid request", http.StatusForbidden)
			return
		}
		var err error
		switch r.PostForm.Get("action") {
		case "connect-photos":
			err = p.startHomeAccess(access)
		case "verify-access":
			err = p.verifyHouseholdAccess(r.Context(), access)
		case "retry-backup":
			err = p.startHouseholdBackup(access)
		default:
			err = p.startHomePreparation(r.Context(), r.PostForm)
		}
		if err != nil {
			message = err.Error()
		} else {
			http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
			return
		}
		view = p.view("", nil)
	}
	link, _ := access.record()
	var identity householdIdentity
	_ = readPrivateJSON(p.dir, householdIdentityFile, &identity)
	header := homeHeader{Name: plan.Home.Name}
	if view.State.HomePreparation != nil {
		header.Status = "preparing"
	}
	model := struct {
		Header                       homeHeader
		OwnerActive                  bool
		PhotosURL, HomeURL           string
		Portal                       bool
		Plan                         homePreparationPlan
		Operation                    *homePreparation
		CSRF, Digest, Error, Warning string
		PhotosRouteIssue             string
	}{header, access.isManagedOwner(link), "https://photos." + plan.Home.Domain, "https://" + plan.Home.Domain, identity.Clients.PortalID != "", plan, view.State.HomePreparation, csrf, plan.digest(), message, view.State.HomeCertificateIssue, photosRouteIssue(view.State.HomePreparation)}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if message != "" {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "home-prepare", model)
}

func photosRouteIssue(op *homePreparation) string {
	if op != nil && op.Status == "interrupted" && op.Issue == "photos-routes" {
		return errPhotosRoutesUnreadable.Error()
	}
	return ""
}

func (p *providerControl) serveHomeWelcome(w http.ResponseWriter, r *http.Request, access *identityAccess) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	op := view.State.HomePreparation
	if op == nil || !op.complete() {
		http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
		return
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		http.Error(w, "Household owner access requires recovery", http.StatusServiceUnavailable)
		return
	}
	warning := view.State.HomeCertificateIssue
	if warning == "" && view.State.HomeProtection != nil && view.State.HomeProtection.Status == "interrupted" {
		warning = "Backup interrupted. Check protection before relying on the previous copy."
	} else if warning == "" {
		h := view.State.HomeProtection
		if h == nil {
			h = verifiedProtection(op.Receipt, op.Window, op.BackupVerifiedAt)
		}
		if h.Due() {
			warning = "A fresh backup is due. Check protection for the last capture date."
		}
	}
	model := struct {
		Header                      homeHeader
		Home                        homeIntent
		HomeURL, PhotosURL, Warning string
		CoreOnly                    bool
	}{homeHeader{Name: op.Plan.Home.Name, Status: "ready"}, op.Plan.Home, "https://" + op.Plan.Home.Domain, "https://photos." + op.Plan.Home.Domain, warning, op.Plan.CoreOnly}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = setupCheckpoint.ExecuteTemplate(w, "home-welcome", model)
}
