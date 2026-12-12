package household

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// IdentityClient trusts only the recorded household CA and the reviewed
// identity address. The browser continues to use the canonical HTTPS issuer.
func IdentityClient(cert Certificate, address string) (*http.Client, error) {
	return ServiceClient(cert, address, "auth."+cert.Domain)
}

// ServiceClient checks a recorded household host against its certificate and
// reviewed private IPv4 address, without changing system-wide DNS or trust.
func ServiceClient(cert Certificate, address, host string) (*http.Client, error) {
	roots, err := cert.Trust(cert.Domain)
	if err != nil {
		return nil, err
	}
	return fixedServiceClient(cert.Domain, address, host, roots)
}

func fixedServiceClient(domain, address, host string, roots *x509.CertPool) (*http.Client, error) {
	ip, err := netip.ParseAddr(address)
	if err != nil || !ip.Is4() {
		return nil, fmt.Errorf("invalid household identity address")
	}
	if !domainName.MatchString(domain) || (host != domain && host != "auth."+domain && host != "photos."+domain) {
		return nil, fmt.Errorf("unexpected household host")
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12}, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != net.JoinHostPort(host, "443") {
			return nil, fmt.Errorf("unexpected household identity endpoint")
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), "443"))
	}}
	return &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

func sameIssuerEndpoint(issuer, address string) bool {
	base, err := url.Parse(issuer)
	if err != nil {
		return false
	}
	endpoint, err := url.Parse(address)
	return err == nil && endpoint.Scheme == "https" && endpoint.Host == base.Host && endpoint.User == nil && endpoint.Fragment == ""
}
