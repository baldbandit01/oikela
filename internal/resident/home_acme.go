package resident

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/acme"
	"oikela/internal/dnsprovider"
	"oikela/internal/household"
)

const homeACMEFile = "home-acme-credentials.json"

type homeACMEProfile struct {
	Domain, Directory, Terms string
	AccountKey               []byte
	AccountID                string
	ValidationResolver       string
	DNS                      dnsprovider.Binding
}

func validACMEURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" &&
		parsed.User == nil && parsed.Fragment == "" && parsed.RawQuery == "" && !parsed.ForceQuery
}

func (p *providerControl) configureHomeACME(form url.Values) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running || p.fatal != nil || p.state.Home == nil || p.state.HomePreparation != nil ||
		p.state.HomeDNS == nil || p.state.HomeDNS.Phase != "verified" || p.state.HomeDNS.Domain != p.state.Home.Domain {
		return fmt.Errorf("verify the private home address before choosing trusted certificates")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before changing certificate settings")
	}
	directory, terms := strings.TrimSpace(form.Get("ca_directory")), strings.TrimSpace(form.Get("ca_terms"))
	if !validACMEURL(directory) || (terms != "" && !validACMEURL(terms)) || form.Get("ca_terms_accepted") != "yes" {
		return fmt.Errorf("provide the selected HTTPS certificate authority and confirm its reviewed terms")
	}
	domain := p.state.Home.Domain
	binding, err := dnsprovider.NewBinding(form.Get("acme_dns_server"), domain, form.Get("acme_dns_key"), form.Get("acme_dns_secret"))
	if err != nil {
		return err
	}
	resolver := strings.TrimSpace(form.Get("acme_resolver"))
	if resolver != "" {
		if _, err := netip.ParseAddr(resolver); err != nil {
			return fmt.Errorf("enter an IP address for the certificate validation resolver")
		}
	}
	var existing homeACMEProfile
	if err := readPrivateJSON(p.dir, homeACMEFile, &existing); err != nil {
		return err
	}
	if existing.Domain != "" {
		if existing.Domain == domain && existing.Directory == directory && existing.Terms == terms && existing.DNS == binding && existing.ValidationResolver == resolver {
			return p.selectACMETrust()
		}
		return fmt.Errorf("the saved certificate authority connection requires reconciliation before replacement")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	privateKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	profile := homeACMEProfile{Domain: domain, Directory: directory, Terms: terms, AccountKey: privateKey, DNS: binding, ValidationResolver: resolver}
	if err := saveHomeACME(p.dir, profile); err != nil {
		return err
	}
	return p.selectACMETrust()
}

func (p *providerControl) selectACMETrust() error {
	previous := p.state.Home.CertificateMode
	p.state.Home.CertificateMode = "acme"
	if err := p.save(); err != nil {
		p.state.Home.CertificateMode = previous
		return err
	}
	return nil
}

func saveHomeACME(dir string, profile homeACMEProfile) error {
	data, err := json.Marshal(profile)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, homeACMEFile), data)
}

// issueHomeACME preserves the account key before any external order and
// reconciles an unfinished DNS challenge after restart.
func (p *providerControl) issueHomeACME(ctx context.Context, domain string, profile homeACMEProfile, photosName bool) (household.Certificate, error) {
	if profile.Domain != domain || profile.DNS.Zone != domain+"." || !validACMEURL(profile.Directory) {
		return household.Certificate{}, fmt.Errorf("the saved certificate authority belongs to a different home")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(profile.AccountKey)
	if err != nil {
		return household.Certificate{}, fmt.Errorf("the recorded certificate authority account key is unavailable")
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return household.Certificate{}, fmt.Errorf("unexpected certificate authority account key")
	}
	client := &acme.Client{Key: key, DirectoryURL: profile.Directory, KID: acme.KeyID(profile.AccountID)}
	if profile.AccountID != "" && !validACMEURL(profile.AccountID) {
		return household.Certificate{}, fmt.Errorf("unexpected recorded certificate authority account identifier")
	}
	directory, err := client.Discover(ctx)
	if err != nil {
		return household.Certificate{}, err
	}
	if directory.Terms != profile.Terms {
		return household.Certificate{}, fmt.Errorf("the certificate authority terms have changed and require review")
	}
	if err := profile.DNS.VerifyZone(ctx); err != nil {
		return household.Certificate{}, err
	}
	publisher := acmeDNSPublisher{dir: p.dir, binding: profile.DNS}
	if profile.ValidationResolver != "" {
		ip, err := netip.ParseAddr(profile.ValidationResolver)
		if err != nil {
			return household.Certificate{}, fmt.Errorf("invalid recorded certificate validation resolver")
		}
		address := net.JoinHostPort(ip.String(), "53")
		publisher.resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		}}
	}
	if err := publisher.reconcile(ctx); err != nil {
		return household.Certificate{}, err
	}
	if profile.AccountID == "" {
		_, err := client.Register(ctx, &acme.Account{}, func(terms string) bool { return terms == profile.Terms })
		if err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
			return household.Certificate{}, err
		}
		if !validACMEURL(string(client.KID)) {
			return household.Certificate{}, fmt.Errorf("the certificate authority returned an unexpected account identifier")
		}
		profile.AccountID = string(client.KID)
		if err := saveHomeACME(p.dir, profile); err != nil {
			return household.Certificate{}, err
		}
	}
	candidate, err := household.IssueDNS01(ctx, client, publisher, domain, photosName)
	if err != nil {
		return household.Certificate{}, err
	}
	return candidate.Certificate(domain)
}
