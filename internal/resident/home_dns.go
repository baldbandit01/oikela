package resident

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"time"

	"oikela/internal/dnsprovider"
)

const dnsCredentialsFile = "home-dns-credentials.json"

type homeDNSOperation struct {
	Domain, Server, KeyName, Challenge, Phase string
	VerifiedAt                                time.Time
}

func (p *providerControl) verifyHomeDomain(ctx context.Context, form url.Values) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fatal != nil || (p.ctx != nil && p.ctx.Err() != nil) {
		return fmt.Errorf("Oikela needs to recover its setup state before verifying DNS")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before verifying DNS")
	}
	if p.state.Home == nil || p.credentials == nil || !p.state.SiteReadiness.matches(p.credentials.Target) ||
		p.state.Job == nil || p.state.Job.Status != "ready" || !p.state.SiteReadiness.confirmsJob(p.state.Job.Review.Plan) {
		return fmt.Errorf("save your home details and verify your environment first")
	}
	home := p.state.Home
	operation := p.state.HomeDNS
	var binding dnsprovider.Binding
	if form.Get("action") == "retry-domain" {
		if operation == nil || operation.Domain != home.Domain || operation.Phase == "verified" {
			return fmt.Errorf("there is no pending domain verification to resume")
		}
		if err := readPrivateJSON(p.dir, dnsCredentialsFile, &binding); err != nil ||
			binding.Zone != home.Domain+"." || binding.Server != operation.Server || binding.KeyName != operation.KeyName {
			return fmt.Errorf("the saved DNS credential could not be recovered")
		}
	} else {
		if operation != nil && operation.Phase != "verified" && operation.Phase != "checking" {
			return fmt.Errorf("resume or reconcile the recorded DNS verification before changing credentials")
		}
		if operation != nil && operation.Phase == "verified" {
			return fmt.Errorf("this domain is already verified")
		}
		if home.AddressMode == "assigned" {
			assigned, err := loadAssignedHomeAddress(p.dir)
			if err != nil || assigned.Domain != home.Domain {
				return fmt.Errorf("the saved provider assignment could not be verified")
			}
			binding = assigned.PrivateDNS
		} else {
			var err error
			binding, err = dnsprovider.NewBinding(form.Get("dns_server"), home.Domain, form.Get("dns_key_name"), form.Get("dns_secret"))
			if err != nil {
				return err
			}
		}
		challenge, err := secret()
		if err != nil {
			return err
		}
		data, err := json.Marshal(binding)
		if err != nil {
			return fmt.Errorf("could not prepare the DNS credential")
		}
		if err := atomicWrite(filepath.Join(p.dir, dnsCredentialsFile), data); err != nil {
			return fmt.Errorf("could not store the DNS credential securely")
		}
		operation = &homeDNSOperation{Domain: home.Domain, Server: binding.Server, KeyName: binding.KeyName, Challenge: challenge, Phase: "checking"}
		p.state.HomeDNS = operation
		if err := p.save(); err != nil {
			p.state.HomeDNS = nil
			return fmt.Errorf("could not record DNS verification")
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if err := binding.VerifyZone(ctx); err != nil {
		return err
	}
	if operation.Phase == "checking" || operation.Phase == "creating" {
		operation.Phase = "creating"
		if err := p.save(); err != nil {
			return fmt.Errorf("could not record the planned DNS change")
		}
		if err := binding.CreateChallenge(ctx, operation.Challenge); err != nil {
			return err
		}
		operation.Phase = "removing"
		if err := p.save(); err != nil {
			operation.Phase = "creating"
			return fmt.Errorf("could not record the confirmed DNS change")
		}
	}
	if operation.Phase != "removing" {
		return fmt.Errorf("unexpected DNS verification phase")
	}
	if err := binding.RemoveChallenge(ctx, operation.Challenge); err != nil {
		return err
	}
	operation.Phase, operation.VerifiedAt = "verified", time.Now().UTC()
	if err := p.save(); err != nil {
		operation.Phase, operation.VerifiedAt = "removing", time.Time{}
		return fmt.Errorf("could not record the completed DNS verification")
	}
	return nil
}
