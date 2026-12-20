package resident

import (
	"context"
	_ "embed"
	"fmt"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

//go:embed photos_owner.sh
var photosOwnerScript string

var photoServerID = regexp.MustCompile("^[0-9a-f]{64}$")
var photoStopID = regexp.MustCompile("^[0-9a-f]{32}$")

type photoControl struct{ Server, Stop, Status string }

func photosOwner(access *identityAccess, r *http.Request) bool {
	if access == nil || access.session(r) != "OIDC" {
		return false
	}
	link, err := access.record()
	return err == nil && access.isManagedOwner(link)
}

// Prepare under the controller lock, then let the guest serialize service
// transitions independently of the long-running archive stream.
func (p *providerControl) photoCommand() ([]string, func(), string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	home, app, job := p.state.HomePreparation, p.state.HomePhotos, p.state.Job
	unavailable := fmt.Errorf("managed Photos service is unavailable")
	if p.fatal != nil || p.credentials == nil || home == nil || !home.complete() || job == nil || job.Status != "ready" ||
		(home.Plan.CoreOnly && (app == nil || app.Status != "ready")) {
		return nil, nil, "", unavailable
	}
	plan := job.Review.Plan
	review, err := plan.Review()
	if err != nil || review.Digest != job.Review.Digest || home.Plan.WorkloadDigest != review.Digest || plan.OperationID == "" {
		return nil, nil, "", unavailable
	}
	args, cleanup, err := p.guestSSH(plan, job.HostKey)
	return args, cleanup, plan.OperationID, err
}

func (p *providerControl) controlPhotos(ctx context.Context, action, server, stop string) (photoControl, error) {
	var result photoControl
	switch {
	case action == "status" && server == "" && stop == "":
	case (action == "stop" || action == "confirm-offline") && photoServerID.MatchString(server) && stop == "":
	case action == "start" && photoServerID.MatchString(server) && photoStopID.MatchString(stop):
	default:
		return result, fmt.Errorf("invalid Photos control")
	}
	args, cleanup, workload, err := p.photoCommand()
	if err != nil {
		return result, err
	}
	defer cleanup()
	limit := 90 * time.Second
	if action == "status" {
		limit = 12 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	cmd.Stdin = strings.NewReader(fmt.Sprintf("OIKELA_WORKLOAD='%s'\naction='%s'\nexpected='%s'\nrelease='%s'\n", workload, action, server, stop) + photosOwnerScript)
	out, err := cmd.Output()
	if err != nil || action != "status" {
		return result, err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 3 && photoServerID.MatchString(fields[0]) {
		switch fields[2] {
		case "available", "offline", "busy", "restart-changed", "restart-unknown":
			if fields[1] == "none" {
				return photoControl{fields[0], fields[1], fields[2]}, nil
			}
		case "stopped", "pending":
			if photoStopID.MatchString(fields[1]) {
				return photoControl{fields[0], fields[1], fields[2]}, nil
			}
		}
	}
	return result, fmt.Errorf("could not confirm owner intent")
}

func (p *providerControl) servePhotoControl(w http.ResponseWriter, r *http.Request, host, csrf string, access *identityAccess) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if !photosOwner(access, r) || r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
		http.Error(w, "Sign in as the household owner and retry from Protection.", http.StatusForbidden)
		return
	}
	action := r.PostForm.Get("action")
	if action != "start" && action != "stop" && action != "confirm-offline" {
		http.Error(w, "Invalid service request", http.StatusBadRequest)
		return
	}
	if _, err := p.controlPhotos(r.Context(), action, r.PostForm.Get("server"), r.PostForm.Get("stop")); err != nil {
		http.Error(w, "Photos could not confirm this change. Return to Protection and check the current state before retrying.", http.StatusServiceUnavailable)
		return
	}
	http.Redirect(w, r, "/home/protection", http.StatusSeeOther)
}
