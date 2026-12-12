package proxmox

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

type ManagedHostIntent struct {
	Node, Operation string
	Allocation      netip.Prefix
	VMID            int
}

// ManagedHostResult excludes the native provider lock credential.
type ManagedHostResult struct {
	Intent   ManagedHostIntent
	Plan     ManagedSegment
	Phase    string
	Deadline time.Time
}

type ManagedHostRequest struct {
	Action string
	Intent ManagedHostIntent
}

const managedHostRequestPath = "/v1/managed-network"

type ManagedHostConnection struct {
	Origin                               string
	HostCertificate                      []byte
	ControllerCertificate, ControllerKey []byte
	Intent                               ManagedHostIntent
}

func managedPeerCertificate(input []byte) (*x509.Certificate, *x509.CertPool, error) {
	block, rest := pem.Decode(input)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, nil, fmt.Errorf("expected one enrolled managed network certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, err
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return cert, roots, nil
}

func verifyManagedPeer(expected *x509.Certificate) func(tls.ConnectionState) error {
	return func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) != 1 || !bytes.Equal(state.PeerCertificates[0].Raw, expected.Raw) {
			return fmt.Errorf("managed network peer certificate differs from enrollment")
		}
		return nil
	}
}

func (c ManagedHostConnection) transportIdentity() (*url.URL, *tls.Config, error) {
	origin, err := url.Parse(c.Origin)
	if err != nil || origin.Scheme != "https" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || origin.Port() == "" {
		return nil, nil, fmt.Errorf("invalid private managed host endpoint")
	}
	ip, err := netip.ParseAddr(origin.Hostname())
	if err != nil || !ip.Is4() || (!ip.IsPrivate() && !ip.IsLoopback()) {
		return nil, nil, fmt.Errorf("managed host endpoint must use a private IPv4 address")
	}
	host, roots, err := managedPeerCertificate(c.HostCertificate)
	if err != nil {
		return nil, nil, err
	}
	identity, err := tls.X509KeyPair(c.ControllerCertificate, c.ControllerKey)
	if err != nil || len(identity.Certificate) != 1 {
		return nil, nil, fmt.Errorf("invalid enrolled controller identity")
	}
	return origin, &tls.Config{
		MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{identity}, VerifyConnection: verifyManagedPeer(host),
	}, nil
}

// Request uses only the pinned private host endpoint. Ordinary proxy
// settings and redirects cannot change the destination of this connection.
func (c ManagedHostConnection) Request(ctx context.Context, action string) (ManagedHostResult, error) {
	if action != "status" && action != "apply" && action != "cancel" && action != "confirm" {
		return ManagedHostResult{}, fmt.Errorf("unsupported managed host request")
	}
	expected, err := PlanManagedSegment(c.Intent.Node, c.Intent.Operation, c.Intent.Allocation, nil, nil)
	if err != nil || c.Intent.VMID < 100 || c.Intent.VMID > 999999999 {
		return ManagedHostResult{}, fmt.Errorf("invalid reviewed managed network scope")
	}
	_, tlsConfig, err := c.transportIdentity()
	if err != nil {
		return ManagedHostResult{}, err
	}
	body, err := json.Marshal(ManagedHostRequest{Action: action, Intent: c.Intent})
	if err != nil {
		return ManagedHostResult{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Origin+managedHostRequestPath, bytes.NewReader(body))
	if err != nil {
		return ManagedHostResult{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	transport := &http.Transport{TLSClientConfig: tlsConfig}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 4 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return ManagedHostResult{}, fmt.Errorf("managed host transport did not confirm the request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ManagedHostResult{}, fmt.Errorf("the managed host rejected or could not reconcile the request")
	}
	var result ManagedHostResult
	decoder := json.NewDecoder(io.LimitReader(response.Body, 4097))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil || result.Intent != c.Intent {
		return ManagedHostResult{}, fmt.Errorf("the managed host returned unexpected operation evidence")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return ManagedHostResult{}, fmt.Errorf("unexpected data in the managed host response")
	}
	switch result.Phase {
	case "not-started":
		if action != "status" || result.Plan != (ManagedSegment{}) {
			return ManagedHostResult{}, fmt.Errorf("unexpected unstarted managed operation")
		}
	case "locking", "locked", "applying", "awaiting-access", "rolled-back", "kept":
		if result.Plan != expected || result.Deadline.IsZero() {
			return ManagedHostResult{}, fmt.Errorf("managed host evidence differs from the reviewed plan")
		}
	default:
		return ManagedHostResult{}, fmt.Errorf("the managed host returned an unknown operation phase")
	}
	if action == "cancel" && result.Phase != "rolled-back" {
		return ManagedHostResult{}, fmt.Errorf("the managed host has not confirmed cancellation")
	}
	if action == "confirm" && result.Phase != "kept" {
		return ManagedHostResult{}, fmt.Errorf("the managed host has not confirmed retention")
	}
	return result, nil
}
