package resident

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"time"
)

const pendingHomeRecoveryFile = "household-recovery-pending.json"

type pendingHomeRecovery struct {
	WorkloadDigest, Verifier string
	ConfirmedAt              time.Time
}

func (p *providerControl) verifyHouseholdAccess(ctx context.Context, access *identityAccess) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	op := p.state.HomePreparation
	if p.fatal != nil || p.running || op == nil || p.state.Job == nil || op.Phase != "access-verification" || op.Status != "waiting" {
		return fmt.Errorf("wait for household access to finish connecting")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		return fmt.Errorf("sign in with the permanent owner account first")
	}
	var identity householdIdentity
	if err := readPrivateJSON(p.dir, householdIdentityFile, &identity); err != nil || identity.Domain != op.Plan.Home.Domain {
		return fmt.Errorf("the recorded owner account could not be checked")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if !op.Plan.CoreOnly {
		if err := p.verifyPhotosOwner(ctx, p.state.Job.Review.Plan, p.state.Job.HostKey, identity.Bootstrap.Username, link.Subject); err != nil {
			return err
		}
	} else if identity.Clients.PortalID == "" {
		return fmt.Errorf("the core home sign-in client is unavailable")
	}
	if identity.Clients.PortalID != "" {
		if err := p.verifyHomePortalOwner(ctx, *p.state.Job, link.Subject); err != nil {
			return err
		}
	}
	op.AccessVerifiedAt = time.Now().UTC()
	op.Phase, op.Detail, op.Updated = "recovery", "The permanent household owner account was verified. Set up independent recovery before protection finishes.", time.Now().UTC()
	return p.save()
}

func (p *providerControl) stageHomeRecovery(access *identityAccess, password, confirm string, hasConfirmation bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	op := p.state.HomePreparation
	if p.fatal != nil || p.running || op == nil || op.Phase != "recovery" || op.Status != "waiting" {
		return fmt.Errorf("independent recovery cannot be changed during this preparation step")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		return fmt.Errorf("activate the household owner account first")
	}
	// Only a pending verifier is staged. Core setup confirms it in the
	// independent check before starting the backup or retiring setup access.
	if op.Plan.CoreOnly && !hasConfirmation {
		if err := validateRecoveryLength(password); err != nil {
			return err
		}
	} else if err := validateRecoveryPassword(password, confirm); err != nil {
		return err
	}
	lock, err := claimLock(p.dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	current, err := access.controller.recoveryVerifier()
	if err != nil {
		return err
	}
	if matchesRecoveryPassword(current, password) {
		return fmt.Errorf("Choose an independent recovery password different from your setup password.")
	}
	verifier, err := prepareRecoveryVerifier(password)
	if err != nil {
		return err
	}
	data, err := json.Marshal(pendingHomeRecovery{WorkloadDigest: op.Plan.WorkloadDigest, Verifier: verifier})
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(p.dir, pendingHomeRecoveryFile), data)
}

func (p *providerControl) confirmHomeRecovery(password string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	op := p.state.HomePreparation
	if p.fatal != nil || op == nil || op.Phase != "recovery" || op.Status != "waiting" {
		return false, fmt.Errorf("there is no independent recovery password to check")
	}
	var pending pendingHomeRecovery
	if err := readPrivateJSON(p.dir, pendingHomeRecoveryFile, &pending); err != nil || pending.WorkloadDigest != op.Plan.WorkloadDigest || pending.Verifier == "" {
		return false, fmt.Errorf("save an independent recovery password first")
	}
	if !matchesRecoveryPassword(pending.Verifier, password) {
		return false, errRecoveryPassword
	}
	if pending.ConfirmedAt.IsZero() {
		pending.ConfirmedAt = time.Now().UTC()
		data, err := json.Marshal(pending)
		if err != nil {
			return false, err
		}
		if err := atomicWrite(filepath.Join(p.dir, pendingHomeRecoveryFile), data); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (p *providerControl) serveHomeRecovery(w http.ResponseWriter, r *http.Request, host, csrf, method string, access *identityAccess, trial bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	if view.State.HomePreparation == nil || view.State.HomePreparation.Phase != "recovery" {
		http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
		return
	}
	if !trial && method != "OIDC" {
		if view.State.HomePreparation.Plan.CoreOnly {
			http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/auth/oidc", http.StatusSeeOther)
		return
	}
	model := struct {
		Header                     homeHeader
		CSRF, Error                string
		Trial, Confirmed, CoreOnly bool
	}{Header: homeHeader{Name: view.State.HomePreparation.Plan.Home.Name, Status: "preparing"}, CSRF: csrf, Trial: trial, CoreOnly: view.State.HomePreparation.Plan.CoreOnly}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != controllerOrigin(host) || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
			http.Error(w, "Invalid recovery request", http.StatusForbidden)
			return
		}
		if trial {
			confirmed, err := p.confirmHomeRecovery(r.PostForm.Get("password"))
			if err != nil {
				model.Error = err.Error()
				if err == errRecoveryPassword {
					model.Error = "That didn’t match the recovery password you chose. Try your saved copy again or change the password."
				}
			} else if confirmed {
				if err := p.startHouseholdBackup(access); err != nil {
					model.Error = "Your recovery password matched, but the backup couldn’t start. Check preparation and try again."
				} else if view.State.HomePreparation.Plan.CoreOnly {
					http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
					return
				} else {
					model.Confirmed = true
				}
			}
		} else if err := p.stageHomeRecovery(access, r.PostForm.Get("password"), r.PostForm.Get("confirm"), r.PostForm.Has("confirm")); err != nil {
			model.Error = err.Error()
		} else {
			http.Redirect(w, r, "/setup/recovery-check", http.StatusSeeOther)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if model.Error != "" {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "home-recovery", model)
}
