package resident

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"oikela/internal/backup"
)

const householdBackupInterval = 24 * time.Hour
const householdBackupRetry = 30 * time.Minute

type householdProtection struct {
	CaptureID          string
	Status, Detail     string
	Receipt            backup.Receipt
	VerifiedAt, NextAt time.Time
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
	p.mu.Lock()
	defer p.mu.Unlock()
	op := p.state.HomePreparation
	if p.fatal != nil || p.running || p.ctx == nil || p.ctx.Err() != nil || op == nil || !op.complete() || p.state.Job == nil || p.state.HomeBackup == nil || p.state.HomeBackup.Phase != "verified" {
		return fmt.Errorf("household protection is busy or unavailable")
	}
	now := time.Now().UTC()
	protection := p.state.HomeProtection
	if protection == nil {
		protection = &householdProtection{Status: "verified", Receipt: op.Receipt, VerifiedAt: op.BackupVerifiedAt, NextAt: op.BackupVerifiedAt.Add(householdBackupInterval)}
		p.state.HomeProtection = protection
		if err := p.save(); err != nil {
			return err
		}
	}
	if !requested && now.Before(protection.NextAt) {
		return nil
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before backing up your home")
	}
	if protection.CaptureID == "" {
		id, err := secret()
		if err != nil {
			return err
		}
		protection.CaptureID = id[:24]
	}
	verifier, err := access.controller.recoveryVerifier()
	if err != nil {
		return fmt.Errorf("the independent recovery record was unavailable")
	}
	protection.Status, protection.Detail = "running", "Capturing and verifying the household backup. Photos may briefly pause."
	if err := p.save(); err != nil {
		return err
	}
	p.running = true
	job, destination, id := *p.state.Job, *p.state.HomeBackup, protection.CaptureID
	profile := op.Plan.archiveProfile()
	if p.state.HomePhotos != nil && p.state.HomePhotos.Status == "ready" {
		profile = coreWithPhotosArchive
	}
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 45*time.Minute)
		defer cancel()
		receipt, err := p.captureHousehold(ctx, job, destination, id, destination.ID, verifier, profile)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.running = false
		now := time.Now().UTC()
		if err == nil {
			protection.Receipt, protection.VerifiedAt, protection.NextAt = receipt, now, now.Add(householdBackupInterval)
			protection.Status, protection.Detail, protection.CaptureID = "verified", "The latest household backup was restored and checked.", ""
		} else {
			protection.Status, protection.Detail, protection.NextAt = "interrupted", err.Error(), now.Add(householdBackupRetry)
			if errors.Is(err, errInvalidHouseholdArchive) {
				protection.CaptureID = ""
			}
		}
		_ = p.save()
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
	protection := view.State.HomeProtection
	if protection == nil {
		protection = &householdProtection{Status: "verified", Receipt: op.Receipt, VerifiedAt: op.BackupVerifiedAt, NextAt: op.BackupVerifiedAt.Add(householdBackupInterval)}
	}
	model := struct {
		Header                      homeHeader
		Protection                  *householdProtection
		CSRF, Error, Verified, Next string
		Management                  bool
	}{homeHeader{Name: op.Plan.Home.Name, Status: "ready"}, protection, csrf, message, protection.VerifiedAt.UTC().Format("2 Jan 2006, 15:04 UTC"), protection.NextAt.UTC().Format("2 Jan 2006, 15:04 UTC"), access.researchOrigin != ""}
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
	receipt, verifiedAt := op.Receipt, op.BackupVerifiedAt
	if protection := view.State.HomeProtection; protection != nil && !protection.VerifiedAt.IsZero() {
		receipt, verifiedAt = protection.Receipt, protection.VerifiedAt
	}
	if receipt.SnapshotID == "" || receipt.SHA256 == "" || verifiedAt.IsZero() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="oikela-recovery-receipt.json"`)
	result := struct {
		backup.Receipt
		VerifiedAt         time.Time
		MountedDestination string `json:",omitempty"`
		RepositoryID       string `json:",omitempty"`
	}{Receipt: receipt, VerifiedAt: verifiedAt}
	if destination := view.State.HomeBackup; destination != nil && destination.Mount != nil {
		result.MountedDestination = destination.Mount.Path
		result.RepositoryID = destination.ID
	}
	_ = json.NewEncoder(w).Encode(result)
}
