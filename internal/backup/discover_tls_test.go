package backup

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscoverFingerprintUsesNormalTLSVerification(t *testing.T) {
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	sum := sha256.Sum256(server.Certificate().Raw)
	got, err := discoverFingerprint(t.Context(), server.URL, roots)
	if err != nil || got != hex.EncodeToString(sum[:]) {
		t.Fatalf("unexpected verified fingerprint: %q %v", got, err)
	}
	if _, err := discoverFingerprint(t.Context(), server.URL, x509.NewCertPool()); err == nil {
		t.Fatal("accepted an untrusted certificate")
	}
	if _, err := discoverFingerprint(t.Context(), strings.Replace(server.URL, "127.0.0.1", "127.0.0.2", 1), roots); err == nil {
		t.Fatal("accepted a different endpoint")
	}
	for _, address := range []string{"http://localhost", "https://user@localhost", "https://localhost/path", "https://localhost/?"} {
		if _, err := backupEndpoint(address); err == nil {
			t.Errorf("accepted %q", address)
		}
	}
}
