package resident

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/dnsprovider"
	"oikela/internal/household"
	"oikela/internal/proxmox"
)

const householdCertificateFile = "household-certificate.json"
const householdIdentityFile = "household-identity.json"

type householdIdentity struct {
	Domain, Address     string
	Bootstrap           household.IdentityBootstrap
	Clients             household.Clients
	ProvisioningRetired bool `json:",omitempty"`
}

func newIdentityBootstrap(domain, activation string, now time.Time) household.IdentityBootstrap {
	now = now.UTC()
	return household.IdentityBootstrap{Username: "owner@" + domain, Activation: activation + "Aa9!", ProvisionExpires: now.Add(2 * time.Hour), LoginExpires: now.AddDate(1, 0, 0)}
}

func (p *providerControl) prepareHomeIdentity(ctx context.Context, workload proxmox.WorkloadPlan, hostKey string, home homeIntent, coreOnly bool) error {
	address, err := netip.ParsePrefix(workload.Address)
	if err != nil {
		return err
	}
	var cert household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &cert); err != nil {
		return err
	}
	if cert.Domain == "" {
		if home.CertificateMode == "acme" {
			if !coreOnly {
				return fmt.Errorf("the reviewed certificate authority profile supports the core household")
			}
			var profile homeACMEProfile
			if err := readPrivateJSON(p.dir, homeACMEFile, &profile); err != nil {
				return err
			}
			cert, err = p.issueHomeACME(ctx, home.Domain, profile, false)
		} else {
			cert, err = household.NewCertificate(home.Domain, time.Now())
		}
		if err != nil {
			return err
		}
		data, err := json.Marshal(cert)
		if err != nil {
			return err
		}
		if err := atomicWrite(filepath.Join(p.dir, householdCertificateFile), data); err != nil {
			return err
		}
	}
	if cert.SystemTrust != (home.CertificateMode == "acme") {
		return fmt.Errorf("the recorded certificate does not match the reviewed trust settings")
	}
	if _, err := cert.Trust(home.Domain); err != nil {
		return err
	}
	var identity householdIdentity
	if err := readPrivateJSON(p.dir, householdIdentityFile, &identity); err != nil {
		return err
	}
	if identity.Domain == "" {
		activation, err := secret()
		if err != nil {
			return err
		}
		identity = householdIdentity{Domain: home.Domain, Address: address.Addr().String(), Bootstrap: newIdentityBootstrap(home.Domain, activation, time.Now())}
		data, err := json.Marshal(identity)
		if err != nil {
			return err
		}
		if err := atomicWrite(filepath.Join(p.dir, householdIdentityFile), data); err != nil {
			return err
		}
	}
	if identity.Domain != home.Domain || identity.Address != address.Addr().String() {
		return fmt.Errorf("the recorded identity belongs to different home settings")
	}
	var dns dnsprovider.Binding
	if err := readPrivateJSON(p.dir, dnsCredentialsFile, &dns); err != nil || dns.Zone != home.Domain+"." {
		return fmt.Errorf("the reviewed DNS credential is unavailable")
	}
	if err := dns.VerifyZone(ctx); err != nil {
		return err
	}
	// Publish only the sign-in endpoint at this stage. Photos remains protected
	// on its local bootstrap interface until the owner account is connected.
	if err := dns.EnsureIPv4(ctx, "auth."+home.Domain, net.ParseIP(identity.Address)); err != nil {
		return err
	}
	script, err := household.PrepareIdentityScript(workload.OperationID, home.Domain, identity.Address, home.Owner, cert, identity.Bootstrap, coreOnly)
	if err != nil {
		return err
	}
	args, cleanup, err := p.guestSSH(workload, hostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader(script)
	if err := command.Run(); err != nil {
		return fmt.Errorf("household sign-in preparation did not confirm a healthy identity service: %w", err)
	}
	client, err := household.IdentityClient(cert, identity.Address)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://auth."+home.Domain+"/.well-known/openid-configuration", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("the controller could not verify the household sign-in certificate")
	}
	defer resp.Body.Close()
	var discovery struct {
		Issuer string `json:"issuer"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&discovery) != nil || discovery.Issuer != "https://auth."+home.Domain {
		return fmt.Errorf("the identity service did not confirm its canonical issuer")
	}
	token, err := p.householdProvisionToken(ctx, workload, hostKey)
	if err != nil {
		return err
	}
	registry := household.Registry{Client: client, Issuer: discovery.Issuer, Token: token, ControllerOrigin: controllerOrigin(p.listenerHost)}
	if p.listenerHost == "" {
		return fmt.Errorf("the local controller callback is unavailable")
	}
	_, err = registry.Register(ctx, workload.OperationID, identity.Bootstrap.Username, home.Domain, controllerOrigin(p.listenerHost)+"/auth/callback", identity.Clients, coreOnly, func(clients household.Clients) error {
		identity.Clients = clients
		data, err := json.Marshal(identity)
		if err != nil {
			return err
		}
		return atomicWrite(filepath.Join(p.dir, householdIdentityFile), data)
	})
	return err
}

func (p *providerControl) householdProvisionToken(ctx context.Context, workload proxmox.WorkloadPlan, hostKey string) (string, error) {
	return p.householdServiceToken(ctx, workload, hostKey, false)
}

func (p *providerControl) householdServiceToken(ctx context.Context, workload proxmox.WorkloadPlan, hostKey string, login bool) (string, error) {
	args, cleanup, err := p.guestSSH(workload, hostKey)
	if err != nil {
		return "", err
	}
	defer cleanup()
	const volume = "/var/lib/docker/volumes/oikela-identity_bootstrap/_data/"
	tokenPath := volume + "provision.pat"
	if login {
		tokenPath = volume + "login-client.pat"
	}
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n head -c 4096 "+tokenPath)...)
	output, err := command.Output()
	token := strings.TrimSpace(string(output))
	if err != nil || len(token) < 32 || len(token) >= 4096 || strings.ContainsAny(token, " \t\r\n") {
		return "", fmt.Errorf("the short-lived household setup credential is unavailable")
	}
	return token, nil
}

func (p *providerControl) serveHouseholdCA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var cert household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &cert); err != nil || cert.Domain == "" {
		http.NotFound(w, r)
		return
	}
	if cert.SystemTrust {
		http.NotFound(w, r)
		return
	}
	if _, err := cert.Trust(cert.Domain); err != nil {
		http.Error(w, "Household certificate requires recovery", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", "attachment; filename=\"oikela-household-ca.pem\"")
	_, _ = w.Write([]byte(cert.CA))
}

func (a *identityAccess) managedIdentityClient(link identityLink) (*http.Client, error) {
	var state householdIdentity
	if err := readPrivateJSON(a.controller.dir, householdIdentityFile, &state); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if state.Domain == "" || link.Issuer != "https://auth."+state.Domain {
		return a.client, nil
	}
	var cert household.Certificate
	if err := readPrivateJSON(a.controller.dir, householdCertificateFile, &cert); err != nil {
		return nil, err
	}
	return household.IdentityClient(cert, state.Address)
}

func (a *identityAccess) isManagedOwner(link identityLink) bool {
	var state householdIdentity
	return readPrivateJSON(a.controller.dir, householdIdentityFile, &state) == nil && state.Domain != "" && state.Clients.Owner != "" &&
		link.Issuer == "https://auth."+state.Domain && link.ClientID == state.Clients.ControllerID && equal(link.Subject, state.Clients.Owner)
}

func (p *providerControl) serveHomeOwner(w http.ResponseWriter, r *http.Request, host, csrf, method string, access *identityAccess) {
	view := p.view("", nil)
	operation := view.State.HomePreparation
	if operation != nil && operation.Plan.CoreOnly {
		if needsOwner(operation, method) {
			p.coreOwner(w, r, host, csrf, access, view)
		} else {
			http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
		}
		return
	}
	if operation == nil || operation.Phase != "owner-activation" || operation.Status != "waiting" {
		http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
		return
	}
	link, err := access.record()
	if err != nil {
		http.Error(w, "Owner account state requires recovery", http.StatusServiceUnavailable)
		return
	}
	if link.Subject != "" {
		http.Redirect(w, r, "/setup/prepare", http.StatusSeeOther)
		return
	}
	if method != "local recovery" {
		http.Error(w, "Resume setup to activate the owner account", http.StatusForbidden)
		return
	}
	var state householdIdentity
	if err := readPrivateJSON(p.dir, householdIdentityFile, &state); err != nil || state.Domain != operation.Plan.Home.Domain || state.Bootstrap.Activation == "" || state.Clients.Owner == "" || state.Clients.ControllerID == "" {
		http.Error(w, "Owner activation state requires recovery", http.StatusServiceUnavailable)
		return
	}
	var certificate household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &certificate); err != nil || certificate.Domain != state.Domain {
		http.Error(w, "Household certificate state requires recovery", http.StatusServiceUnavailable)
		return
	}
	model := struct {
		Header                                  homeHeader
		Home, Username, Activation, CSRF, Error string
		SystemTrust                             bool
	}{homeHeader{Name: operation.Plan.Home.Name, Status: "preparing"}, operation.Plan.Home.Name, state.Bootstrap.Username, state.Bootstrap.Activation, csrf, "", certificate.SystemTrust}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if host != p.listenerHost || r.Header.Get("Origin") != controllerOrigin(host) || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) || r.PostForm.Get("action") != "activate-owner" {
			http.Error(w, "Invalid owner activation request", http.StatusForbidden)
			return
		}
		link = identityLink{Issuer: "https://auth." + state.Domain, ClientID: state.Clients.ControllerID, ClientSecret: state.Clients.ControllerSecret, Subject: state.Clients.Owner}
		if err := access.start(w, r, host, link, true); err == nil {
			return
		} else {
			model.Error = err.Error()
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if model.Error != "" {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "home-owner", model)
}
