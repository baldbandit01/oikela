package household

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/acme"
)

// DNS01Publisher owns durable recording, propagation verification and exact
// cleanup of challenges; it is separate from private service DNS.
type DNS01Publisher interface {
	Publish(context.Context, string, string) error
	Remove(context.Context, string, string) error
}

type acmeOrderClient interface {
	AuthorizeOrder(context.Context, []acme.AuthzID, ...acme.OrderOption) (*acme.Order, error)
	GetAuthorization(context.Context, string) (*acme.Authorization, error)
	DNS01ChallengeRecord(string) (string, error)
	Accept(context.Context, *acme.Challenge) (*acme.Challenge, error)
	WaitAuthorization(context.Context, string) (*acme.Authorization, error)
	WaitOrder(context.Context, string) (*acme.Order, error)
	CreateOrderCert(context.Context, string, []byte, bool) ([][]byte, string, error)
}

// IssuedTLS is a candidate, not a deployed certificate. The caller must
// persist it privately and verify the actual endpoint before promoting it.
type IssuedTLS struct {
	Chain, Key string
	Expires    time.Time
	PhotosName bool
}

// IssueDNS01 uses a caller-registered account at the household's selected CA.
// The same operation can be used for renewal without replacing the live key
// or certificate before the candidate validates.
func IssueDNS01(ctx context.Context, client *acme.Client, dns DNS01Publisher, domain string, photos bool) (IssuedTLS, error) {
	if client == nil || client.Key == nil || client.DirectoryURL == "" {
		return IssuedTLS{}, fmt.Errorf("an explicit ACME account and directory are required")
	}
	return issueDNS01Names(ctx, client, dns, domain, photos, nil)
}

func issueDNS01(ctx context.Context, client acmeOrderClient, dns DNS01Publisher, domain string, roots *x509.CertPool) (IssuedTLS, error) {
	return issueDNS01Names(ctx, client, dns, domain, false, roots)
}

func issueDNS01Names(ctx context.Context, client acmeOrderClient, dns DNS01Publisher, domain string, photos bool, roots *x509.CertPool) (IssuedTLS, error) {
	if !domainName.MatchString(domain) || !strings.Contains(domain, ".") || strings.Contains(domain, "..") || dns == nil {
		return IssuedTLS{}, fmt.Errorf("a household DNS name and validation provider are required")
	}
	names := []string{domain, "auth." + domain}
	if photos {
		names = append(names, "photos."+domain)
	}
	expected := make(map[string]bool, len(names))
	for _, name := range names {
		expected[name] = true
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	order, err := client.AuthorizeOrder(ctx, acme.DomainIDs(names...))
	if err != nil {
		return IssuedTLS{}, err
	}
	seen := make(map[string]bool)
	for _, location := range order.AuthzURLs {
		auth, err := client.GetAuthorization(ctx, location)
		if err != nil {
			return IssuedTLS{}, err
		}
		host := auth.Identifier.Value
		if auth.Identifier.Type != "dns" || !expected[host] || seen[host] || auth.Wildcard {
			return IssuedTLS{}, fmt.Errorf("CA returned an unexpected household authorization")
		}
		seen[host] = true
		if auth.Status == acme.StatusValid {
			continue
		}
		if err := validateDNS01(ctx, client, dns, location, auth); err != nil {
			return IssuedTLS{}, err
		}
	}
	if len(seen) != len(expected) {
		return IssuedTLS{}, fmt.Errorf("CA did not provide all household authorizations")
	}
	ready, err := client.WaitOrder(ctx, order.URI)
	if err != nil {
		return IssuedTLS{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return IssuedTLS{}, err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: names}, key)
	if err != nil {
		return IssuedTLS{}, err
	}
	chain, _, err := client.CreateOrderCert(ctx, ready.FinalizeURL, csr, true)
	if err != nil {
		return IssuedTLS{}, err
	}
	if len(chain) == 0 {
		return IssuedTLS{}, fmt.Errorf("CA returned no certificate")
	}
	leaf, err := x509.ParseCertificate(chain[0])
	if err != nil {
		return IssuedTLS{}, err
	}
	pub, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || !pub.Equal(&key.PublicKey) || len(leaf.DNSNames) != len(names) ||
		len(leaf.IPAddresses)+len(leaf.EmailAddresses)+len(leaf.URIs) != 0 {
		return IssuedTLS{}, fmt.Errorf("issued certificate differs from the reviewed key or household names")
	}
	var bundle strings.Builder
	for _, der := range chain {
		bundle.WriteString(certPEM("CERTIFICATE", der))
	}
	for _, name := range leaf.DNSNames {
		if !expected[name] {
			return IssuedTLS{}, fmt.Errorf("unexpected household certificate name")
		}
		delete(expected, name)
	}
	pk, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return IssuedTLS{}, err
	}
	candidate := IssuedTLS{Chain: bundle.String(), Key: certPEM("PRIVATE KEY", pk), Expires: leaf.NotAfter, PhotosName: photos}
	if err := candidate.householdCertificate(domain).verifyChain(roots); err != nil {
		return IssuedTLS{}, fmt.Errorf("issued household chain could not be verified: %w", err)
	}
	return candidate, nil
}

func (candidate IssuedTLS) householdCertificate(domain string) Certificate {
	return Certificate{Domain: domain, Leaf: candidate.Chain, LeafKey: candidate.Key, SystemTrust: true, PhotosName: candidate.PhotosName}
}

func (candidate IssuedTLS) Certificate(domain string) (Certificate, error) {
	cert := candidate.householdCertificate(domain)
	if _, err := cert.Trust(domain); err != nil {
		return Certificate{}, err
	}
	return cert, nil
}

func validateDNS01(ctx context.Context, client acmeOrderClient, dns DNS01Publisher, location string, auth *acme.Authorization) (err error) {
	if auth.Status != acme.StatusPending {
		return fmt.Errorf("CA authorization is not pending")
	}
	for _, challenge := range auth.Challenges {
		if challenge.Type != "dns-01" {
			continue
		}
		value, err := client.DNS01ChallengeRecord(challenge.Token)
		if err != nil {
			return err
		}
		host := auth.Identifier.Value
		return func() (err error) {
			// Publish may fail after writing; cleanup must reconcile exact value
			// and is attempted even when the parent operation is canceled.
			defer func() {
				cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
				defer cancel()
				err = errors.Join(err, dns.Remove(cleanup, host, value))
			}()
			if err := dns.Publish(ctx, host, value); err != nil {
				return err
			}
			if _, err := client.Accept(ctx, challenge); err != nil {
				return err
			}
			checked, err := client.WaitAuthorization(ctx, location)
			if err != nil {
				return err
			}
			if checked.Status != acme.StatusValid || checked.Identifier != auth.Identifier || checked.Wildcard {
				return fmt.Errorf("CA did not validate the reviewed household name")
			}
			return nil
		}()
	}
	return fmt.Errorf("CA did not offer DNS-01 for the household name")
}
