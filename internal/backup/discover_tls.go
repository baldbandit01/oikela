package backup

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"time"
)

// DiscoverFingerprint hands Kopia a pin only after normal TLS chain and
// hostname verification. No account details are sent during discovery.
func DiscoverFingerprint(ctx context.Context, address string) (string, error) {
	return discoverFingerprint(ctx, address, nil)
}

func discoverFingerprint(ctx context.Context, address string, roots *x509.CertPool) (string, error) {
	u, err := backupEndpoint(address)
	if err != nil {
		return "", err
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	dialer := tls.Dialer{NetDialer: &net.Dialer{}, Config: &tls.Config{
		ServerName: u.Hostname(), RootCAs: roots, MinVersion: tls.VersionTLS12,
	}}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return "", fmt.Errorf("Oikela could not verify this backup address. Check the address and connection. For a private certificate, ask the service administrator for its trusted fingerprint")
	}
	defer conn.Close()
	state := conn.(*tls.Conn).ConnectionState()
	if len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 {
		return "", fmt.Errorf("backup certificate was not verified")
	}
	digest := sha256.Sum256(state.PeerCertificates[0].Raw)
	return hex.EncodeToString(digest[:]), nil
}

func backupEndpoint(address string) (*url.URL, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("enter the HTTPS address of your backup server")
	}
	return u, nil
}
