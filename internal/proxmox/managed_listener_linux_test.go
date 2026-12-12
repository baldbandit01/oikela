//go:build linux

package proxmox

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func managedTestCertificate(t *testing.T, role x509.ExtKeyUsage) ([]byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{role}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk})
}

func TestManagedTransportPinsBothPeersAndMatchesReceipt(t *testing.T) {
	serverCert, serverKey := managedTestCertificate(t, x509.ExtKeyUsageServerAuth)
	controllerCert, controllerKey := managedTestCertificate(t, x509.ExtKeyUsageClientAuth)
	otherCert, otherKey := managedTestCertificate(t, x509.ExtKeyUsageClientAuth)
	tlsConfig, err := (managedHostListener{HostCertificate: serverCert, HostKey: serverKey, ControllerCertificate: controllerCert}).tlsConfig()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skipf("local listener unavailable: %v", err)
	}
	intent := ManagedHostIntent{Node: "home", Operation: "abcdef0123456789abcdef01", Allocation: netip.MustParsePrefix("10.244.6.0/28"), VMID: 9147}
	var requests atomic.Int32
	var wrongReceipt atomic.Bool
	execute := func(_ context.Context, input io.Reader, out io.Writer) error {
		requests.Add(1)
		request, err := decodeManagedHostRequest(input)
		if err != nil {
			return err
		}
		if wrongReceipt.Load() {
			request.Intent.VMID++
		}
		return json.NewEncoder(out).Encode(ManagedHostResult{Intent: request.Intent, Phase: "not-started"})
	}
	server := &httptest.Server{Listener: listener, TLS: tlsConfig, Config: &http.Server{Handler: managedListenerHandler(netip.MustParseAddr("127.0.0.1"), execute)}}
	server.StartTLS()
	defer server.Close()
	connection := ManagedHostConnection{Origin: server.URL, HostCertificate: serverCert, ControllerCertificate: controllerCert, ControllerKey: controllerKey, Intent: intent}
	if result, err := connection.Request(t.Context(), "status"); err != nil || result.Phase != "not-started" {
		t.Fatalf("enrolled request failed: %+v, %v", result, err)
	}
	wrongController := connection
	wrongController.ControllerCertificate, wrongController.ControllerKey = otherCert, otherKey
	if _, err := wrongController.Request(t.Context(), "status"); err == nil {
		t.Fatal("accepted an unenrolled controller")
	}
	wrongHost := connection
	wrongHost.HostCertificate, _ = managedTestCertificate(t, x509.ExtKeyUsageServerAuth)
	if _, err := wrongHost.Request(t.Context(), "status"); err == nil {
		t.Fatal("accepted a different host certificate")
	}
	if requests.Load() != 1 {
		t.Fatal("untrusted clients reached the host executor")
	}
	wrongReceipt.Store(true)
	if _, err := connection.Request(t.Context(), "status"); err == nil {
		t.Fatal("accepted a receipt for a different operation scope")
	}
}

func TestManagedSSHStreamsOnlyTheAuthorizedGuest(t *testing.T) {
	serverCert, serverKey := managedTestCertificate(t, x509.ExtKeyUsageServerAuth)
	controllerCert, controllerKey := managedTestCertificate(t, x509.ExtKeyUsageClientAuth)
	security, err := (managedHostListener{HostCertificate: serverCert, HostKey: serverKey, ControllerCertificate: controllerCert}).tlsConfig()
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skipf("local listener unavailable: %v", err)
	}
	intent := ManagedHostIntent{Node: "home", Operation: "abcdef0123456789abcdef01", Allocation: netip.MustParsePrefix("10.244.6.0/28"), VMID: 9147}
	var connected atomic.Int32
	guest := func(_ context.Context, requested ManagedHostIntent) (net.Conn, time.Time, error) {
		if requested != intent {
			return nil, time.Time{}, fmt.Errorf("unapproved workload")
		}
		connected.Add(1)
		local, peer := net.Pipe()
		go func() {
			defer peer.Close()
			data := make([]byte, 4)
			if _, err := io.ReadFull(peer, data); err == nil {
				_, _ = peer.Write(append([]byte("SSH-"), data...))
			}
		}()
		return local, time.Now().Add(time.Second), nil
	}
	handler := managedSSHHandler(netip.MustParseAddr("127.0.0.1"), guest)
	server := &httptest.Server{Listener: listener, TLS: security, Config: &http.Server{Handler: handler}}
	server.StartTLS()
	defer server.Close()
	connection := ManagedHostConnection{Origin: server.URL, HostCertificate: serverCert, ControllerCertificate: controllerCert, ControllerKey: controllerKey, Intent: intent}
	input, writer := io.Pipe()
	defer input.Close()
	defer writer.Close()
	go func() { _, _ = writer.Write([]byte("test")) }()
	var result bytes.Buffer
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := connection.ProxyGuestSSH(ctx, input, &result); err != nil || result.String() != "SSH-test" {
		t.Fatalf("managed SSH stream did not preserve guest bytes: %q, %v", result.String(), err)
	}
	connection.Intent.VMID++
	blocked, unblock := io.Pipe()
	defer blocked.Close()
	defer unblock.Close()
	if err := connection.ProxyGuestSSH(ctx, blocked, io.Discard); err == nil || connected.Load() != 1 {
		t.Fatal("a different workload reached the authorized guest socket")
	}
}
