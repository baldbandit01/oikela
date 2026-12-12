package household

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/acme"
)

type loopbackChallengeRecords struct {
	mu     sync.Mutex
	values map[string]string
}

func (r *loopbackChallengeRecords) Publish(_ context.Context, name, value string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.values[name] = value
	return nil
}
func (r *loopbackChallengeRecords) Remove(_ context.Context, name, value string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.values[name] != value {
		return fmt.Errorf("challenge removal did not match the published record")
	}
	delete(r.values, name)
	return nil
}

// Exercise the real ACME client through a local protocol fixture. The
// fixture checks challenge publication and signs the submitted CSR.
func TestLoopbackACMECompletesDNS01Order(t *testing.T) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign, NotBefore: time.Now().Add(-time.Minute),
		NotAfter: time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	accountKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	records := &loopbackChallengeRecords{values: make(map[string]string)}
	names := []string{"home.example", "auth.home.example"}
	issuer := issuanceFixture{key: caKey, ca: ca}
	var server *httptest.Server
	var orderMu sync.Mutex
	var issued []byte
	valid := make(map[string]bool)
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		orderMu.Lock()
		defer orderMu.Unlock()
		w.Header().Set("Replay-Nonce", "fixture-nonce")
		write := func(status int, value any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(value)
		}
		order := func(status string) map[string]any {
			w.Header().Set("Location", server.URL+"/order")
			return map[string]any{"status": status, "finalize": server.URL + "/finalize",
				"certificate": server.URL + "/certificate", "authorizations": []string{
					server.URL + "/authz/" + names[0], server.URL + "/authz/" + names[1]}}
		}
		switch req.URL.Path {
		case "/directory":
			write(200, map[string]string{"newNonce": server.URL + "/nonce",
				"newAccount": server.URL + "/account", "newOrder": server.URL + "/new-order"})
		case "/nonce":
			w.WriteHeader(http.StatusNoContent)
		case "/new-order":
			write(http.StatusCreated, order("pending"))
		case "/order":
			if !valid[names[0]] || !valid[names[1]] {
				http.Error(w, "authorization missing", http.StatusBadRequest)
				return
			}
			write(200, order("ready"))
		case "/finalize":
			var jws struct{ Payload string }
			if err := json.NewDecoder(req.Body).Decode(&jws); err != nil {
				http.Error(w, "invalid JWS", 400)
				return
			}
			payload, err := base64.RawURLEncoding.DecodeString(jws.Payload)
			var data struct{ CSR string }
			if err != nil || json.Unmarshal(payload, &data) != nil {
				http.Error(w, "invalid payload", 400)
				return
			}
			csr, err := base64.RawURLEncoding.DecodeString(data.CSR)
			if err != nil {
				http.Error(w, "invalid CSR", 400)
				return
			}
			chain, _, err := issuer.CreateOrderCert(req.Context(), "", csr, true)
			if err != nil {
				http.Error(w, "could not sign CSR", 400)
				return
			}
			issued = chain[0]
			write(200, order("valid"))
		case "/certificate":
			w.Header().Set("Content-Type", "application/pem-certificate-chain")
			_, _ = fmt.Fprint(w, certPEM("CERTIFICATE", issued))
		default:
			kind, name, _ := strings.Cut(strings.TrimPrefix(req.URL.Path, "/"), "/")
			token := "lab-" + name
			challenge := map[string]string{"type": "dns-01", "token": token,
				"url": server.URL + "/challenge/" + name, "status": "pending"}
			switch kind {
			case "authz":
				status := "pending"
				if valid[name] {
					status = "valid"
				}
				write(200, map[string]any{"status": status, "identifier": map[string]string{
					"type": "dns", "value": name}, "challenges": []any{challenge}})
			case "challenge":
				value, _ := (&acme.Client{Key: accountKey}).DNS01ChallengeRecord(token)
				records.mu.Lock()
				published := records.values[name]
				records.mu.Unlock()
				if published != value {
					http.Error(w, "DNS proof missing", http.StatusBadRequest)
					return
				}
				valid[name] = true
				challenge["status"] = "valid"
				write(200, challenge)
			default:
				http.NotFound(w, req)
			}
		}
	}))
	defer server.Close()
	client := &acme.Client{Key: accountKey, KID: acme.KeyID(server.URL + "/account/1"),
		DirectoryURL: server.URL + "/directory", HTTPClient: server.Client()}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	got, err := issueDNS01(ctx, client, records, names[0], roots)
	if err != nil || got.Chain == "" || got.Key == "" {
		t.Fatalf("loopback ACME order failed: %v", err)
	}
	records.mu.Lock()
	defer records.mu.Unlock()
	if len(records.values) != 0 {
		t.Fatal("DNS validation records remained after issuance")
	}
}
