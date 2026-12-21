package resident

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"oikela/internal/dnsprovider"
	"oikela/internal/household"
	"oikela/internal/photos"
	"oikela/internal/proxmox"
)

func (p *providerControl) startHomeAccess(access *identityAccess) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fatal != nil || p.running || p.ctx.Err() != nil {
		return fmt.Errorf("wait for Oikela to finish its current work")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before verifying access")
	}
	op := p.state.HomePreparation
	if p.credentials == nil || p.state.Job == nil || op == nil || !((op.Phase == "owner-activation" && op.Status == "waiting") || ((op.Phase == "photos-access" || op.Phase == "core-access") && op.Status == "interrupted")) {
		return fmt.Errorf("there is no household access operation to resume")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		return fmt.Errorf("activate the permanent owner account first")
	}
	op.Status, op.Phase, op.Detail, op.Issue, op.Updated = "running", "photos-access", "Connecting Photos to your household account and private address.", "", time.Now().UTC()
	coreOnly := op.Plan.CoreOnly
	if coreOnly {
		op.Phase, op.Detail = "core-access", "Connecting your home to your permanent owner account."
	}
	if err := p.save(); err != nil {
		return err
	}
	p.running = true
	job := *p.state.Job
	home := op.Plan.Home
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 20*time.Minute)
		defer cancel()
		var err error
		if p.syntheticHomeRun.access != nil {
			err = p.syntheticHomeRun.access(ctx)
		} else {
			err = p.prepareHomeAccess(ctx, job, home, coreOnly)
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.finishHomeAccess(op, coreOnly, err)
	}()
	return nil
}

// finishHomeAccess runs under p.mu and preserves the exact retry stage.
func (p *providerControl) finishHomeAccess(op *homePreparation, coreOnly bool, err error) {
	p.running = false
	op.Status, op.Detail = "interrupted", "Oikela could not confirm household access. "
	if err != nil {
		if errors.Is(err, errPhotosRoutesUnreadable) {
			op.Issue = "photos-routes"
		}
		op.Detail += err.Error()
	} else {
		op.Status, op.Phase, op.Detail = "waiting", "access-verification", "Open Photos and sign in with your household account to verify access."
		if coreOnly {
			op.Detail = "Confirm your owner access to the household."
		}
	}
	op.Updated = time.Now().UTC()
	_ = p.save()
}

func (p *providerControl) prepareHomeAccess(ctx context.Context, job providerJob, home homeIntent, coreOnly bool) error {
	var identity householdIdentity
	if err := readPrivateJSON(p.dir, householdIdentityFile, &identity); err != nil || identity.Domain != home.Domain {
		return fmt.Errorf("the recorded household sign-in client is unavailable")
	}
	var cert household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &cert); err != nil || cert.Domain != home.Domain {
		return fmt.Errorf("the household TLS certificate is unavailable")
	}
	if coreOnly {
		if err := p.verifyGuest(ctx, job.Review.Plan, job.HostKey); err != nil {
			return err
		}
		if err := p.installHomePortal(ctx, job, home, identity, cert, true); err != nil {
			return err
		}
		client, err := household.ServiceClient(cert, identity.Address, home.Domain)
		if err != nil {
			return err
		}
		if err := waitForCorePortal(ctx, client, home.Domain); err != nil {
			return err
		}
		var dns dnsprovider.Binding
		if err := readPrivateJSON(p.dir, dnsCredentialsFile, &dns); err != nil || dns.Zone != home.Domain+"." {
			return fmt.Errorf("the reviewed DNS credential is unavailable")
		}
		return dns.EnsureIPv4(ctx, home.Domain, net.ParseIP(identity.Address))
	}
	if identity.Clients.PhotosID == "" || identity.Clients.PhotosSecret == "" {
		return fmt.Errorf("the recorded Photos sign-in client is unavailable")
	}
	portal := identity.Clients.PortalID != ""
	if portal {
		if err := p.verifyGuest(ctx, job.Review.Plan, job.HostKey); err != nil {
			return err
		}
		if err := p.installHomePortal(ctx, job, home, identity, cert, false); err != nil {
			return err
		}
	}
	if err := p.installPhotosAccess(ctx, job, home, identity, cert, portal); err != nil {
		return err
	}
	var dns dnsprovider.Binding
	if err := readPrivateJSON(p.dir, dnsCredentialsFile, &dns); err != nil || dns.Zone != home.Domain+"." {
		return fmt.Errorf("the reviewed DNS credential is unavailable")
	}
	for _, name := range []string{"photos." + home.Domain, home.Domain} {
		if err := dns.EnsureIPv4(ctx, name, net.ParseIP(identity.Address)); err != nil {
			return err
		}
	}
	return nil
}

func (p *providerControl) installPhotosAccess(ctx context.Context, job providerJob, home homeIntent, identity householdIdentity, cert household.Certificate, portal bool) error {
	password, err := secret()
	if err != nil {
		return err
	}
	script, err := photos.ConnectScript(job.Review.Plan.OperationID, home.Domain, identity.Address, home.Owner, password, identity.Clients.PhotosID, identity.Clients.PhotosSecret, portal, cert.SystemTrust)
	if err != nil {
		return err
	}
	if err := p.verifyGuest(ctx, job.Review.Plan, job.HostKey); err != nil {
		return err
	}
	args, cleanup, err := p.guestSSH(job.Review.Plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := runPhotosConnect(ctx, args, job.Review.Plan.OperationID, script); err != nil {
		return photosGuestError(err, "Photos did not confirm its protected sign-in configuration")
	}
	if p.syntheticPhotosTLS != nil {
		return p.syntheticPhotosTLS(ctx)
	}
	return verifyHouseholdPhotosTLS(ctx, cert, identity.Address)
}

// The service manager reports a process active before the HTTPS proxy has a
// usable backend. Verify actual readiness through the reviewed TLS endpoint,
// retrying only within a bounded window instead of failing a normal startup.
func waitForCorePortal(ctx context.Context, client *http.Client, domain string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+domain+"/_health", nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusNoContent {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the home's trusted address did not become ready: %w", ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func verifyHouseholdPhotosTLS(ctx context.Context, cert household.Certificate, address string) error {
	host := "photos." + cert.Domain
	client, err := household.ServiceClient(cert, address, host)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/api/server/features", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("the controller could not verify Photos at its reviewed HTTPS address")
	}
	defer resp.Body.Close()
	var features struct{ OAuth, PasswordLogin bool }
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&features) != nil || !features.OAuth || features.PasswordLogin {
		return fmt.Errorf("Photos did not confirm household sign-in settings over HTTPS")
	}
	return nil
}

func (p *providerControl) verifyPhotosOwner(ctx context.Context, workload proxmox.WorkloadPlan, hostKey, username, subject string) error {
	// Values are JSON-encoded into a private stdin script. psql variables quote
	// the exact expected account as SQL data, with a read-only transaction.
	if _, ok := normalizeHomeDomain(strings.TrimPrefix(username, "owner@")); !ok || !strings.HasPrefix(username, "owner@") || subject == "" || strings.ContainsAny(subject, "\r\n") {
		return fmt.Errorf("the recorded Photos owner is unavailable")
	}
	for _, r := range subject {
		if r < '0' || r > '9' {
			return fmt.Errorf("invalid Photos owner subject")
		}
	}
	args, cleanup, err := p.guestSSH(workload, hostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	script := `set -eu
cd /opt/oikela-household
` + fmt.Sprintf("test \"$(cat operation)\" = '%s'\n", workload.OperationID) + `docker compose exec -T database psql -U postgres -d immich -v ON_ERROR_STOP=1 -qAt ` + fmt.Sprintf("-v expected_email='%s' -v expected_subject='%s'", username, subject) + ` <<'SQL'
BEGIN READ ONLY;
SELECT count(*) FROM public."user" WHERE email = :'expected_email' AND "oauthId" = :'expected_subject' AND "isAdmin";
COMMIT;
SQL
`
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader(script)
	output, err := command.Output()
	if err != nil || strings.TrimSpace(string(output)) != "1" {
		return fmt.Errorf("open Photos and sign in with your owner account before checking access")
	}
	return nil
}
