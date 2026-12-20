package resident

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"oikela/internal/household"
)

const privateRelayFile = "home-private-relay.json"

type homeRemoteOperation struct {
	Review, Status, Detail string
	Updated                time.Time
	VerifiedAt             time.Time `json:",omitempty"`
}

func loadPrivateRelay(dir string, state providerState) (household.PrivateRelay, string, error) {
	var relay household.PrivateRelay
	if err := readPrivateJSON(dir, privateRelayFile, &relay); err != nil || relay.Domain == "" {
		return relay, "", err
	}
	review, err := privateRelayReview(state, relay)
	return relay, review, err
}

func privateRelayReview(state providerState, relay household.PrivateRelay) (string, error) {
	home, job := state.HomePreparation, state.Job
	if home == nil || !home.complete() || job == nil || job.Status != "ready" || job.Review.Digest != home.Plan.WorkloadDigest {
		return "", fmt.Errorf("complete your local household before choosing private access away")
	}
	address, err := netip.ParsePrefix(job.Review.Plan.Address)
	gateway, gatewayErr := netip.ParseAddr(job.Review.Plan.Gateway)
	if err != nil || gatewayErr != nil {
		return "", fmt.Errorf("the household network scope could not be recovered")
	}
	if err := relay.Validate(home.Plan.Home.Domain, address.Masked(), gateway); err != nil {
		return "", err
	}
	data, err := json.Marshal(relay)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(home.Plan.digest()+"\n"), data...))
	return hex.EncodeToString(sum[:]), nil
}

// EnrollPrivateRelay records one scoped configuration from the owner's
// chosen relay provider. The browser still controls deployment approval.
func EnrollPrivateRelay(dir string, input io.Reader) error {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return fmt.Errorf("use the existing private controller state directory")
	}
	lock, err := claimLock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	raw, err := io.ReadAll(io.LimitReader(input, 8193))
	if err != nil || len(raw) > 8192 {
		return fmt.Errorf("invalid private relay configuration size")
	}
	var relay household.PrivateRelay
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&relay); err != nil {
		return fmt.Errorf("invalid private relay configuration")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("unexpected private relay configuration data")
	}
	var state providerState
	if err := readPrivateJSON(dir, providerStateFile, &state); err != nil {
		return err
	}
	review, err := privateRelayReview(state, relay)
	if err != nil {
		return err
	}
	_, existing, err := loadPrivateRelay(dir, state)
	if err != nil {
		return err
	}
	if existing != "" && existing != review {
		return fmt.Errorf("reconcile the existing private relay before replacement")
	}
	if existing == review {
		return nil
	}
	return atomicWrite(filepath.Join(dir, privateRelayFile), raw)
}

func (p *providerControl) changePrivateRelay(access *identityAccess, review string, enabled bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running || p.fatal != nil || p.ctx == nil || p.ctx.Err() != nil || p.credentials == nil {
		return fmt.Errorf("wait for the current household operation")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before connecting access away")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		return fmt.Errorf("sign in with your permanent owner account")
	}
	relay, expected, err := loadPrivateRelay(p.dir, p.state)
	if err != nil || expected == "" || !equal(review, expected) {
		return fmt.Errorf("review the recorded private connection before enabling it")
	}
	op := p.state.HomeRemote
	if op == nil {
		if !enabled {
			return fmt.Errorf("there is no private connection to disable")
		}
		op = &homeRemoteOperation{Review: expected}
		p.state.HomeRemote = op
	}
	if op.Review != expected || op.Status == "running" ||
		(enabled && (op.Status == "awaiting-check" || op.Status == "verified")) {
		return fmt.Errorf("review the saved private access operation")
	}
	op.Status, op.Detail, op.Updated, op.VerifiedAt = "running", "Connecting your home to its private relay.", time.Now().UTC(), time.Time{}
	if !enabled {
		op.Detail = "Turning off access through the private relay."
	}
	if err := p.save(); err != nil {
		return err
	}
	p.running = true
	job := *p.state.Job
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 15*time.Minute)
		defer cancel()
		var err error
		if enabled {
			err = p.installPrivateRelay(ctx, job, relay)
		} else {
			err = p.stopPrivateRelay(ctx, job)
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.running = false
		op.Updated = time.Now().UTC()
		if err != nil {
			op.Status, op.Detail = "interrupted", err.Error()
		} else if enabled {
			op.Status, op.Detail = "awaiting-check", "The private connection is installed. Confirm your household address from an enrolled device on another network."
		} else {
			op.Status, op.Detail, op.VerifiedAt = "disabled", "The private relay is off. Your local household remains available.", time.Time{}
		}
		_ = p.save()
	}()
	return nil
}

func (p *providerControl) stopPrivateRelay(ctx context.Context, job providerJob) error {
	review, err := job.Review.Plan.Review()
	if err != nil || review.Digest != job.Review.Digest {
		return fmt.Errorf("the verified workload scope could not be recovered")
	}
	args, cleanup, err := p.guestSSH(job.Review.Plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	const script = `set -euo pipefail
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_OPERATION"
test "$(cat private-relay/operation)" = "$OIKELA_OPERATION"
test "$(cat /opt/oikela-home-portal/operation)" = "$OIKELA_OPERATION"
systemctl disable --now oikela-private-relay.service
test ! -e /sys/class/net/oikela-relay
if nft list table inet oikela_private_relay >/dev/null 2>&1; then exit 1; fi
rm -f /opt/oikela-home-portal/relay-devices /var/lib/oikela-home-portal/owner-source
`
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader("OIKELA_OPERATION='" + job.Review.Plan.OperationID + "'\n" + script)
	if err := command.Run(); err != nil {
		return fmt.Errorf("the household guest could not confirm the relay was disabled: %w", err)
	}
	return nil
}

func (p *providerControl) confirmPrivateRelay(ctx context.Context, access *identityAccess, review string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	op := p.state.HomeRemote
	if p.running || p.fatal != nil || op == nil || (op.Status != "awaiting-check" && op.Status != "verified") || p.state.Job == nil {
		return fmt.Errorf("connect your private relay before checking access away")
	}
	relay, expected, err := loadPrivateRelay(p.dir, p.state)
	if err != nil || expected == "" || !equal(op.Review, expected) || !equal(review, expected) {
		return fmt.Errorf("the reviewed private relay configuration changed")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		return fmt.Errorf("sign in as the permanent owner before checking access")
	}
	job := *p.state.Job
	args, cleanup, err := p.guestSSH(job.Review.Plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	const script = `set -euo pipefail
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_OPERATION"
test "$(cat private-relay/operation)" = "$OIKELA_OPERATION"
systemctl is-active --quiet oikela-private-relay.service
head -c 1024 /var/lib/oikela-home-portal/owner-source
nft -j list counter inet oikela_private_relay household_https
`
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader("OIKELA_OPERATION='" + job.Review.Plan.OperationID + "'\n" + script)
	raw, err := command.Output()
	if err != nil {
		return fmt.Errorf("sign in to your home on an enrolled device connected from another network, then check again")
	}
	proof, err := verifyPrivateRelayProof(raw, relay.Devices, link.Subject, op.Updated, time.Now())
	if err != nil {
		return err
	}
	op.Status, op.Detail, op.VerifiedAt = "verified", "A household owner sign-in from an enrolled private device was verified.", proof.VerifiedAt
	return p.save()
}

func verifyPrivateRelayProof(data []byte, devices []netip.Addr, owner string, since, now time.Time) (household.OwnerSourceProof, error) {
	var proof household.OwnerSourceProof
	var counters struct {
		NFTables []struct {
			Counter struct {
				Name    string
				Packets uint64
			}
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if len(data) > 8192 || decoder.Decode(&proof) != nil || decoder.Decode(&counters) != nil ||
		!equal(proof.Subject, owner) || !slices.Contains(devices, proof.Address) ||
		!proof.VerifiedAt.After(since) || proof.VerifiedAt.Before(now.Add(-10*time.Minute)) ||
		proof.VerifiedAt.After(now.Add(30*time.Second)) {
		return household.OwnerSourceProof{}, fmt.Errorf("sign in to your home on an enrolled device connected from another network, then check again")
	}
	for _, entry := range counters.NFTables {
		if entry.Counter.Name == "household_https" && entry.Counter.Packets > 0 {
			return proof, nil
		}
	}
	return household.OwnerSourceProof{}, fmt.Errorf("Oikela could not confirm HTTPS traffic through the private relay")
}

func (p *providerControl) installPrivateRelay(ctx context.Context, job providerJob, relay household.PrivateRelay) error {
	plan := job.Review.Plan
	address, err := netip.ParsePrefix(plan.Address)
	gateway, gatewayErr := netip.ParseAddr(plan.Gateway)
	if err != nil || gatewayErr != nil {
		return fmt.Errorf("the reviewed household network could not be recovered")
	}
	script, err := household.PreparePrivateRelayScript(plan.OperationID, relay.Domain, address, gateway, relay)
	if err != nil {
		return err
	}
	if err := p.verifyGuest(ctx, plan, job.HostKey); err != nil {
		return err
	}
	args, cleanup, err := p.guestSSH(plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader(script)
	if err := command.Run(); err != nil {
		return fmt.Errorf("the household guest could not confirm its private relay configuration: %w", err)
	}
	return nil
}

func (p *providerControl) servePrivateRelay(w http.ResponseWriter, r *http.Request, host, csrf, method string, access *identityAccess) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	home := view.State.HomePreparation
	link, err := access.record()
	if home == nil || !home.complete() || err != nil || !access.isManagedOwner(link) {
		http.NotFound(w, r)
		return
	}
	relay, review, err := loadPrivateRelay(p.dir, view.State)
	model := struct {
		Header                             homeHeader
		Provider, URL, Review, CSRF, Error string
		OwnerSession                       bool
		Operation                          *homeRemoteOperation
	}{Header: homeHeader{Name: home.Plan.Home.Name, Status: "ready"}, Provider: relay.Provider, URL: "https://" + home.Plan.Home.Domain,
		Review: review, CSRF: csrf, OwnerSession: method == "OIDC", Operation: view.State.HomeRemote}
	if err != nil {
		model.Error = err.Error()
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if method != "OIDC" || r.Header.Get("Origin") != controllerOrigin(host) || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
			http.Error(w, "Invalid private access request", http.StatusForbidden)
			return
		}
		var err error
		switch r.PostForm.Get("action") {
		case "deploy", "disable":
			err = p.changePrivateRelay(access, r.PostForm.Get("review"), r.PostForm.Get("action") == "deploy")
		case "verify":
			err = p.confirmPrivateRelay(r.Context(), access, r.PostForm.Get("review"))
		default:
			http.Error(w, "Invalid private access action", http.StatusBadRequest)
			return
		}
		if err != nil {
			model.Error = err.Error()
		} else {
			http.Redirect(w, r, "/home/remote", http.StatusSeeOther)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if model.Error != "" && r.Method == http.MethodPost {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "home-remote", model)
}
