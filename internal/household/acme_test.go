package household

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/acme"
)

type failingACME struct {
	acmeOrderClient
	accepted bool
}

func (*failingACME) DNS01ChallengeRecord(string) (string, error) { return "reviewed-value", nil }
func (c *failingACME) Accept(context.Context, *acme.Challenge) (*acme.Challenge, error) {
	c.accepted = true
	return nil, errors.New("simulated CA failure")
}

type dnsJournalFixture struct {
	cancel             context.CancelFunc
	published, removed bool
}

func (d *dnsJournalFixture) Publish(_ context.Context, host, value string) error {
	d.published = host == "home.example" && value == "reviewed-value"
	d.cancel()
	return errors.New("simulated lost write response")
}

func (d *dnsJournalFixture) Remove(ctx context.Context, host, value string) error {
	d.removed = ctx.Err() == nil && host == "home.example" && value == "reviewed-value"
	return nil
}

func TestDNS01ReconcilesAmbiguousWriteAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := &failingACME{}
	dns := &dnsJournalFixture{cancel: cancel}
	auth := &acme.Authorization{Status: acme.StatusPending, Identifier: acme.AuthzID{Type: "dns", Value: "home.example"},
		Challenges: []*acme.Challenge{{Type: "dns-01"}, {Type: "http-01"}}}
	if err := validateDNS01(ctx, client, dns, "authz", auth); err == nil ||
		!dns.published || !dns.removed || client.accepted {
		t.Fatalf("unsafe challenge handling: published=%t removed=%t accepted=%t err=%v", dns.published, dns.removed, client.accepted, err)
	}
}

type issuanceFixture struct {
	acmeOrderClient
	key   *ecdsa.PrivateKey
	ca    *x509.Certificate
	extra bool
}

func (f *issuanceFixture) AuthorizeOrder(_ context.Context, ids []acme.AuthzID, _ ...acme.OrderOption) (*acme.Order, error) {
	if !slices.Equal(ids, acme.DomainIDs("home.example", "auth.home.example")) {
		return nil, errors.New("unexpected names")
	}
	return &acme.Order{URI: "order", AuthzURLs: []string{"home.example", "auth.home.example"}}, nil
}
func (*issuanceFixture) GetAuthorization(_ context.Context, host string) (*acme.Authorization, error) {
	return &acme.Authorization{Status: acme.StatusValid, Identifier: acme.AuthzID{Type: "dns", Value: host}}, nil
}
func (*issuanceFixture) WaitOrder(context.Context, string) (*acme.Order, error) {
	return &acme.Order{FinalizeURL: "finalize"}, nil
}
func (f *issuanceFixture) CreateOrderCert(_ context.Context, _ string, raw []byte, _ bool) ([][]byte, string, error) {
	csr, err := x509.ParseCertificateRequest(raw)
	if err != nil {
		return nil, "", err
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, "", err
	}
	names := csr.DNSNames
	if f.extra {
		names = append(names, "unreviewed.home.example")
	}
	serial, err := certificateSerial()
	if err != nil {
		return nil, "", err
	}
	leaf := &x509.Certificate{SerialNumber: serial, DNSNames: names,
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, f.ca, csr.PublicKey, f.key)
	return [][]byte{der}, "", err
}

func TestACMECandidateRequiresReviewedNamesAndTrustedChain(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := &x509.Certificate{SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(2 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	client := &issuanceFixture{key: key, ca: ca}
	dns := &dnsJournalFixture{}
	first, err := issueDNS01(t.Context(), client, dns, "home.example", pool)
	if err != nil || first.Chain == "" || first.Key == "" || first.Expires.IsZero() {
		t.Fatalf("trusted candidate not returned: %v", err)
	}
	renewed, err := issueDNS01(t.Context(), client, dns, "home.example", pool)
	if err != nil || renewed.Key == first.Key {
		t.Fatalf("renewal did not issue a distinct key: %v", err)
	}
	for _, candidate := range []IssuedTLS{first, renewed} {
		pair, err := tls.X509KeyPair([]byte(candidate.Chain), []byte(candidate.Key))
		if err != nil {
			t.Fatal(err)
		}
		server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		server.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
		server.StartTLS()
		t.Cleanup(server.Close)
		for _, name := range []string{"home.example", "auth.home.example", "other.home.example"} {
			transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: name}}
			probe := &http.Client{Transport: transport, Timeout: 5 * time.Second}
			resp, err := probe.Get(server.URL)
			transport.CloseIdleConnections()
			if resp != nil {
				resp.Body.Close()
			}
			want := name != "other.home.example"
			if (err == nil && resp.StatusCode == http.StatusNoContent) != want {
				t.Fatalf("unexpected TLS result for %s: %v", name, err)
			}
		}
	}
	if _, err := issueDNS01(t.Context(), client, dns, "home.example", x509.NewCertPool()); err == nil {
		t.Fatal("accepted untrusted chain")
	}
	client.extra = true
	if _, err := issueDNS01(t.Context(), client, dns, "home.example", pool); err == nil {
		t.Fatal("accepted an unreviewed certificate name")
	}
}
