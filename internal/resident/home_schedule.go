package resident

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"oikela/internal/backup"
)

const householdBackupInterval = 24 * time.Hour
const householdBackupRetry = 30 * time.Minute

type householdProtection struct {
	Window, Pending    captureWindow
	VerifiedProfile    householdArchiveProfile `json:",omitempty"`
	Control            photoControl            `json:"-"`
	ServiceDetail      string                  `json:"-"`
	IncludesPhotos     bool                    `json:"-"`
	CaptureID          string
	Status, Detail     string
	Receipt            backup.Receipt
	VerifiedAt, NextAt time.Time
}

// Display only the known space warning inline. Other stored diagnostic
// details remain in the activity panel and never control retry behavior.
func (h householdProtection) DriveFull() bool {
	return h.Detail == backup.ErrDestinationFull.Error()
}

func (p *providerControl) backupSchedule(access *identityAccess) {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		p.refreshHouseholdCertificate()
		// Core access proof is emitted by the actual portal OIDC callback.
		// Once available, advance automatically without asking the owner to
		// run the controller's integration check by hand.
		view := p.view("", nil)
		if op := view.State.HomePreparation; op != nil && op.Plan.CoreOnly && op.Phase == "access-verification" && op.Status == "waiting" {
			_ = p.verifyHouseholdAccess(p.ctx, access)
		}
		_ = p.startScheduledBackup(access, false)
		select {
		case <-p.ctx.Done():
			return
		case <-timer.C:
		}
	}
}

func (p *providerControl) startScheduledBackup(access *identityAccess, requested bool) error {
	return p.scheduleBackup(access, requested, time.Now, p.captureHousehold)
}

type captureFunc func(context.Context, providerJob, homeBackupOperation, string, string, string, householdArchiveProfile) (backup.Receipt, error)

func (p *providerControl) scheduleBackup(access *identityAccess, requested bool, clock func() time.Time, capture captureFunc) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	op := p.state.HomePreparation
	if p.fatal != nil || p.running || p.ctx == nil || p.ctx.Err() != nil || op == nil || !op.complete() {
		return fmt.Errorf("household protection is busy or unavailable")
	}
	now := clock().UTC()
	protection := p.state.HomeProtection
	if protection == nil {
		protection = verifiedProtection(op.Receipt, op.Window, op.BackupVerifiedAt)
		p.state.HomeProtection = protection
		if err := p.saveBackupProgress(*protection); err != nil {
			return err
		}
	}
	if !requested && now.Before(protection.NextAt) && (protection.Status != "verified" || protection.Window.known(protection.VerifiedAt)) {
		return nil
	}
	previous := *protection
	blocked := func(reason string) error {
		protection.Status, protection.Detail, protection.NextAt = "interrupted", reason, now.Add(householdBackupRetry)
		if err := p.saveBackupProgress(previous); err != nil {
			return err
		}
		return errors.New(reason)
	}
	if p.state.Job == nil || p.state.HomeBackup == nil || p.state.HomeBackup.Phase != "verified" {
		return blocked("The backup destination or home is unavailable. Check the connection before retrying.")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return blocked("wait for the controller update before backing up your home")
	}
	if protection.CaptureID == "" {
		id, err := secret()
		if err != nil {
			return blocked("A backup operation could not be created.")
		}
		protection.CaptureID = id[:24]
	}
	verifier, err := access.controller.recoveryVerifier()
	if err != nil {
		return blocked("the independent recovery record was unavailable")
	}
	protection.Status, protection.Detail = "running", "Capturing and verifying the household backup."
	if err := p.saveBackupProgress(previous); err != nil {
		return err
	}
	p.running = true
	// Reconciliation reuses the snapshot ID but never a worker's authority.
	attempt := &backupAttempt{id: protection.CaptureID}
	p.attempt = attempt
	job, destination, id := *p.state.Job, *p.state.HomeBackup, protection.CaptureID
	profile := op.Plan.archiveProfile()
	if p.state.HomePhotos != nil && p.state.HomePhotos.Status == "ready" {
		profile = coreWithPhotosArchive
	}
	attempt.profile = profile
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 45*time.Minute)
		defer cancel()
		receipt, err := capture(ctx, job, destination, id, destination.ID, verifier, profile)
		p.finishBackup(attempt, receipt, err, clock().UTC())
	}()
	return nil
}

func (p *providerControl) serveProtection(w http.ResponseWriter, r *http.Request, host, csrf string, access *identityAccess) {
	p.serveProtectionAtOrigin(w, r, controllerOrigin(host), csrf, access)
}

func (p *providerControl) serveProtectionAtOrigin(w http.ResponseWriter, r *http.Request, origin, csrf string, access *identityAccess) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	op := view.State.HomePreparation
	if op == nil || !op.complete() {
		http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
		return
	}
	var message string
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != origin || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) || r.PostForm.Get("action") != "backup-now" {
			http.Error(w, "Invalid backup request", http.StatusForbidden)
			return
		}
		if err := p.startScheduledBackup(access, true); err == nil {
			http.Redirect(w, r, "/home/protection", http.StatusSeeOther)
			return
		} else {
			message = err.Error()
		}
		view = p.view("", nil)
	}
	point := view.State.selectedProtection()
	protection := view.State.HomeProtection
	if protection == nil {
		protection = point
	}
	w.Header().Set("Cache-Control", "no-store")
	protection.IncludesPhotos = !op.Plan.CoreOnly || (view.State.HomePhotos != nil && view.State.HomePhotos.Status == "ready")
	// Service changes belong to the resident owner route. A separate
	// management listener must opt into its own route and origin checks.
	if protection.IncludesPhotos && r.TLS == nil && photosOwner(access, r) {
		control, err := p.controlPhotos(r.Context(), "status", "", "")
		if err != nil {
			control.Status = "unknown"
		}
		protection.Control = control
	}
	// A verified receipt describes an earlier capture. It cannot tell us
	// whether the guest is currently able to take another combined backup.
	var photosBlocked bool
	switch protection.Control.Status {
	case "offline", "busy", "stopped", "pending", "restart-changed", "restart-unknown":
		photosBlocked = true
	}
	if !view.SaveFailed && protection.IncludesPhotos && protection.Status == "interrupted" && !photosBlocked {
		protection.ServiceDetail = p.photoAccess(r.Context(), op.Plan.Home.Domain, verifyHouseholdPhotosTLS)
	}
	scope, uncertain := view.State.receiptDescription(point)
	now := time.Now()
	summary := view.welcomeBackup(now)
	header := view.completedHeader(summary)
	header.Management = access != nil && access.researchOrigin != ""
	if message != "" || protection.Status != "verified" ||
		protection.Control.Status == "unknown" || photosBlocked {
		header.Status = "attention"
	}
	if view.SaveFailed {
		message = "Oikela couldn’t save progress. Keep the previous receipt. Check controller storage and restart the controller before trying again."
	}
	model := struct {
		SaveFailed, Uncertain, HasReceipt, FutureCheck, PhotosBlocked, ReceiptChanged bool
		Backup                                                                        welcomeBackup
		Point                                                                         *householdProtection
		Scope                                                                         string
		Header                                                                        homeHeader
		Protection                                                                    *householdProtection
		CSRF, Error, Verified, Next                                                   string
	}{
		Backup: summary, ReceiptChanged: r.URL.Query().Get("receipt") == "changed",
		PhotosBlocked: photosBlocked, SaveFailed: view.SaveFailed, Header: header, Protection: protection, CSRF: csrf, Error: message,
		Point: point, Scope: scope, Uncertain: uncertain, HasReceipt: summary.Selection != "", FutureCheck: point.VerifiedAt.After(now),
		Verified: point.VerifiedAt.UTC().Format("2 Jan 2006, 15:04 UTC"),
	}
	if protection.NextAt.After(now) && protection.Status != "running" && !model.FutureCheck {
		model.Next = protection.NextAt.UTC().Format("2 Jan 2006, 15:04 UTC")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if message != "" {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "home-protection", model)
}

func (p *providerControl) serveRecoveryReceipt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	op := view.State.HomePreparation
	if op == nil || !op.complete() {
		http.NotFound(w, r)
		return
	}
	h := view.State.selectedProtection()
	// Older direct downloads have no point parameter and still request the latest receipt.
	query, err := url.ParseQuery(r.URL.RawQuery)
	selection, bound := query["point"]
	if err != nil || (bound && (len(selection) != 1 || selection[0] == "" || !equal(selection[0], view.State.receiptSelection(h)))) {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, "/home/protection?receipt=changed", http.StatusSeeOther)
		return
	}
	receipt, verifiedAt, window := h.Receipt, h.VerifiedAt, h.Window
	if !h.hasReceipt() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="oikela-recovery-receipt.json"`)
	result := struct {
		backup.Receipt
		VerifiedAt         time.Time
		CaptureInterval    *captureWindow `json:",omitempty"`
		Coverage           string
		MountedDestination string `json:",omitempty"`
		RepositoryID       string `json:",omitempty"`
	}{Receipt: receipt, VerifiedAt: verifiedAt}
	result.Coverage = "Capture time unknown. Archive checked only. Coverage of later changes is unknown."
	if window.known(verifiedAt) {
		result.CaptureInterval = &window
		result.Coverage = "Archive checked only. This copy may miss later changes made during capture. It excludes changes made after capture ended."
	}
	if destination := view.State.HomeBackup; destination != nil && destination.Mount != nil {
		result.MountedDestination = destination.Mount.Path
		result.RepositoryID = destination.ID
	}
	if format := query.Get("format"); format == "guide" || format == "copy" {
		profile := view.State.verifiedScope(h)
		latest := view.State.HomeProtection
		incomplete := latest != nil && (latest.Status == "running" || latest.Status == "interrupted")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="Oikela-recovery-guide.txt"`)
		var guide bytes.Buffer
		writeOfflineGuide(&guide, profile, window, verifiedAt, incomplete, view.State.recoveryChecklist())
		receiptJSON, err := json.Marshal(result)
		if err != nil {
			w.Header().Del("Content-Disposition")
			http.Error(w, "Could not prepare your receipt.", http.StatusInternalServerError)
			return
		}
		receiptJSON = append(receiptJSON, '\n')
		guide.Write(receiptJSON)
		if format == "copy" {
			p.saveOfflineCopy(w, guide.Bytes(), receiptJSON)
		} else {
			_, _ = w.Write(guide.Bytes())
		}
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}
