package resident

import (
	_ "embed"
	"fmt"
	"net/http"
	"os/exec"
	"time"

	"oikela/internal/distribution"
)

//go:embed updates.html
var updatesHTML string
var updatesPage = adminTemplate("updates", updatesHTML)

type updatesView struct {
	Nav                            adminNav
	CSRF, Version, Message         string
	Check                          releaseCheck
	Update                         updateState
	Available, Installable, Source bool
}

func (p *providerControl) availableUpdate() string {
	var check releaseCheck
	if readPrivateJSON(p.dir, releaseCheckFile, &check) == nil && check.Release.valid() &&
		newerRelease(p.version, check.Release.Version) {
		return check.Release.Version
	}
	return ""
}

func (p *providerControl) updates(w http.ResponseWriter, r *http.Request, host, csrf string, browserSession bool) {
	view := updatesView{Source: distribution.Available(), Nav: adminNav{"account", csrf, true}, CSRF: csrf, Version: p.version}
	status := http.StatusOK
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 2048)
		if !browserSession || r.Header.Get("Origin") != controllerOrigin(host) ||
			r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
			http.Error(w, "Invalid update request", http.StatusForbidden)
			return
		}
		var err error
		switch r.PostForm.Get("action") {
		case "check":
			err = checkControllerRelease(r.Context(), p.dir)
		case "install":
			err = p.queueUpdate(r.PostForm.Get("version"), r.PostForm.Get("sha256"))
		default:
			err = fmt.Errorf("unknown update action")
		}
		if err == nil {
			http.Redirect(w, r, "/auth/updates", http.StatusSeeOther)
			return
		}
		status, view.Message = http.StatusConflict, err.Error()
	} else if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := readPrivateJSON(p.dir, releaseCheckFile, &view.Check); err != nil {
		http.Error(w, "Release check requires recovery", http.StatusServiceUnavailable)
		return
	}
	if err := readPrivateJSON(p.dir, updateStateFile, &view.Update); err != nil {
		http.Error(w, "Update state requires recovery", http.StatusServiceUnavailable)
		return
	}
	view.Available = view.Check.Release.valid() && newerRelease(p.version, view.Check.Release.Version)
	_, installErr := enrolledUpdateExecutable(p.dir)
	view.Installable = installErr == nil && view.Check.Error == "" && !view.Update.busy() && time.Since(view.Check.At) <= 48*time.Hour
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = updatesPage.Execute(w, view)
}

func (p *providerControl) queueUpdate(version, checksum string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running || p.state.EnrollmentPending || (p.state.Job != nil && p.state.Job.Status == "running") {
		return fmt.Errorf("finish the current provider operation before installing an update")
	}
	active, err := enrolledUpdateExecutable(p.dir)
	if err != nil {
		return err
	}
	var previous updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &previous); err != nil {
		return err
	}
	if previous.busy() {
		return fmt.Errorf("a controller update is already in progress")
	}
	var check releaseCheck
	if err := readPrivateJSON(p.dir, releaseCheckFile, &check); err != nil {
		return err
	}
	if check.Error != "" || !check.Release.valid() || !newerRelease(p.version, version) || time.Since(check.At) > 48*time.Hour ||
		check.Release.Version != version || !equal(check.Release.SHA256, checksum) {
		return fmt.Errorf("check for updates and review the latest release again")
	}
	next := updateState{Release: check.Release, Status: "queued", Message: "The approved update is queued."}
	if err := writeUpdateJSON(p.dir, updateStateFile, next); err != nil {
		return err
	}
	if err := exec.CommandContext(p.ctx, "systemd-run", "--user", "--collect", "--unit=oikela-controller-update",
		"--property=RuntimeMaxSec=6m", "--", active, "resident", "--state", p.dir, "apply-update").Run(); err != nil {
		next.Status, next.Message = "failed", "Could not start the controller update service."
		_ = writeUpdateJSON(p.dir, updateStateFile, next)
		return fmt.Errorf("%s", next.Message)
	}
	return nil
}
