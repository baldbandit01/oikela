package resident

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/crypto/acme"
	"oikela/internal/dnsprovider"
	"oikela/internal/household"
)

func TestHomeACMEConfigurationPersistsReviewedScopeAndAccountKey(t *testing.T) {
	dir := t.TempDir()
	p := &providerControl{dir: dir, state: providerState{
		Home:    &homeIntent{Domain: "home.example"},
		HomeDNS: &homeDNSOperation{Domain: "home.example", Phase: "verified"},
	}}
	form := url.Values{
		"ca_directory": {"https://ca.example/directory"}, "ca_terms": {"https://ca.example/terms"},
		"acme_dns_server": {"192.0.2.53"}, "acme_dns_key": {"home-validation."},
		"acme_dns_secret": {base64.StdEncoding.EncodeToString(make([]byte, 32))},
		"acme_resolver":   {"192.0.2.54"},
	}
	if err := p.configureHomeACME(form); err == nil {
		t.Fatal("CA terms were never confirmed")
	}
	form.Set("ca_terms_accepted", "yes")
	if err := p.configureHomeACME(form); err != nil {
		t.Fatal(err)
	}
	var first homeACMEProfile
	if err := readPrivateJSON(dir, homeACMEFile, &first); err != nil || first.Domain != "home.example" || first.DNS.Zone != "home.example." ||
		first.ValidationResolver != "192.0.2.54" || p.state.Home.CertificateMode != "acme" || first.AccountID != "" {
		t.Fatalf("reviewed profile was not recorded: %v", err)
	}
	if _, err := x509.ParsePKCS8PrivateKey(first.AccountKey); err != nil {
		t.Fatal("account key was not stored")
	}
	if err := p.configureHomeACME(form); err != nil {
		t.Fatal(err)
	}
	var repeated homeACMEProfile
	if err := readPrivateJSON(dir, homeACMEFile, &repeated); err != nil || !bytes.Equal(first.AccountKey, repeated.AccountKey) {
		t.Fatal("retry replaced the saved certificate authority account key")
	}
	form.Set("ca_directory", "https://different.example/directory")
	if err := p.configureHomeACME(form); err == nil {
		t.Fatal("accepted replacement of the reviewed certificate authority")
	}
	var state providerState
	if err := readPrivateJSON(dir, providerStateFile, &state); err != nil || state.Home.CertificateMode != "acme" {
		t.Fatal("reviewed trust mode was not bound to the household state")
	}
}

func TestLocalACMEProductLifecycle(t *testing.T) {
	if os.Getenv("OIKELA_ACME_TEST_CHILD") == "" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		command := exec.Command(executable, "-test.run=^TestLocalACMEProductLifecycle$", "-test.v")
		command.Env = append(os.Environ(), "OIKELA_ACME_TEST_CHILD=1")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("isolated trust fixture failed: %v\n%s", err, output)
		}
		return
	}
	testLocalACMEProductLifecycle(t)
}

func testLocalACMEProductLifecycle(t *testing.T) {
	const domain = "home.example"
	const zone = domain + "."
	const keyName = "validation-key."
	secret := base64.StdEncoding.EncodeToString(make([]byte, 32))
	listener := loopbackTestListener(t)
	var mu sync.Mutex
	records := map[string]string{}
	dnsServer := &dns.Server{Listener: listener, Net: "tcp", TsigSecret: map[string]string{keyName: secret},
		MsgAcceptFunc: func(h dns.Header) dns.MsgAcceptAction {
			if int(h.Bits>>11)&0xf == dns.OpcodeUpdate && h.Qdcount == 1 && h.Ancount == 1 && h.Nscount == 1 {
				return dns.MsgAccept
			}
			return dns.DefaultMsgAcceptFunc(h)
		}}
	dnsServer.Handler = dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		mu.Lock()
		defer mu.Unlock()
		reply := new(dns.Msg).SetReply(req)
		reply.Authoritative = true
		signed := req.IsTsig() != nil && w.TsigStatus() == nil
		if len(req.Question) != 1 {
			reply.Rcode = dns.RcodeFormatError
			_ = w.WriteMsg(reply)
			return
		}
		q := req.Question[0]
		switch req.Opcode {
		case dns.OpcodeQuery:
			switch {
			case q.Name == zone && q.Qtype == dns.TypeSOA:
				reply.Answer = []dns.RR{&dns.SOA{Hdr: dns.RR_Header{Name: zone, Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: 60}, Ns: "ns." + zone, Mbox: "hostmaster." + zone, Serial: 1}}
			case q.Qtype == dns.TypeTXT && records[q.Name] != "":
				reply.Answer = []dns.RR{&dns.TXT{Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 60}, Txt: []string{records[q.Name]}}}
			default:
				reply.Rcode = dns.RcodeNameError
			}
		case dns.OpcodeUpdate:
			if !signed || q.Name != zone || len(req.Ns) != 1 || len(req.Answer) != 1 {
				reply.Rcode = dns.RcodeRefused
				break
			}
			change, ok := req.Ns[0].(*dns.TXT)
			if !ok || len(change.Txt) != 1 || (change.Hdr.Name != "_acme-challenge."+zone &&
				change.Hdr.Name != "_acme-challenge.auth."+zone && change.Hdr.Name != "_acme-challenge.photos."+zone) {
				reply.Rcode = dns.RcodeRefused
				break
			}
			name, value := change.Hdr.Name, change.Txt[0]
			switch {
			case change.Hdr.Class == dns.ClassINET && records[name] == "" && req.Answer[0].Header().Class == dns.ClassNONE:
				records[name] = value
			case change.Hdr.Class == dns.ClassNONE && records[name] == value:
				before, ok := req.Answer[0].(*dns.TXT)
				if !ok || len(before.Txt) != 1 || before.Txt[0] != value {
					reply.Rcode = dns.RcodeNXRrset
					break
				}
				delete(records, name)
			default:
				reply.Rcode = dns.RcodeRefused
			}
		default:
			reply.Rcode = dns.RcodeRefused
		}
		if signed {
			reply.SetTsig(keyName, dns.HmacSHA256, 300, time.Now().Unix())
		}
		_ = w.WriteMsg(reply)
	})
	started := make(chan struct{})
	dnsServer.NotifyStartedFunc = func() { close(started) }
	go func() { _ = dnsServer.ActivateAndServe() }()
	t.Cleanup(func() { _ = dnsServer.Shutdown() })
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("DNS fixture did not start")
	}
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
	}}

	authority, err := household.NewCertificate(domain, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rootBlock, _ := pem.Decode([]byte(authority.CA))
	root, err := x509.ParseCertificate(rootBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	privateBlock, _ := pem.Decode([]byte(authority.CAKey))
	caKey, err := x509.ParsePKCS8PrivateKey(privateBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	accountKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	accountDER, err := x509.MarshalPKCS8PrivateKey(accountKey)
	if err != nil {
		t.Fatal(err)
	}
	var server *httptest.Server
	var unavailable atomic.Bool
	var orderMu sync.Mutex
	accountRegistrations, orders := 0, 0
	valid := map[string]bool{}
	var issued []byte
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		orderMu.Lock()
		defer orderMu.Unlock()
		w.Header().Set("Replay-Nonce", "local-nonce")
		write := func(status int, value any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(value)
		}
		names := []string{domain, "auth." + domain}
		if orders == 3 && req.URL.Path != "/new-order" {
			names = append(names, "photos."+domain)
		}
		order := func(status string) map[string]any {
			w.Header().Set("Location", server.URL+"/order")
			auth := make([]string, 0, len(names))
			for _, name := range names {
				auth = append(auth, server.URL+"/authz/"+name)
			}
			return map[string]any{"status": status, "finalize": server.URL + "/finalize", "certificate": server.URL + "/certificate", "authorizations": auth}
		}
		switch req.URL.Path {
		case "/directory":
			if unavailable.Load() {
				http.Error(w, "fixture authority offline", http.StatusServiceUnavailable)
				return
			}
			write(200, map[string]any{"newNonce": server.URL + "/nonce", "newAccount": server.URL + "/account", "newOrder": server.URL + "/new-order"})
		case "/nonce":
			w.WriteHeader(http.StatusNoContent)
		case "/account":
			accountRegistrations++
			w.Header().Set("Location", server.URL+"/account/1")
			write(http.StatusCreated, map[string]string{"status": "valid"})
		case "/new-order":
			orders++
			if orders == 3 {
				names = append(names, "photos."+domain)
			}
			valid = map[string]bool{}
			write(http.StatusCreated, order("pending"))
		case "/order":
			for _, name := range names {
				if !valid[name] {
					http.Error(w, "validation missing", 400)
					return
				}
			}
			write(200, order("ready"))
		case "/finalize":
			var jws struct{ Payload string }
			if json.NewDecoder(req.Body).Decode(&jws) != nil {
				http.Error(w, "invalid request", 400)
				return
			}
			payload, err := base64.RawURLEncoding.DecodeString(jws.Payload)
			var data struct{ CSR string }
			if err != nil || json.Unmarshal(payload, &data) != nil {
				http.Error(w, "invalid payload", 400)
				return
			}
			csrDER, err := base64.RawURLEncoding.DecodeString(data.CSR)
			if err != nil {
				http.Error(w, "invalid CSR", 400)
				return
			}
			csr, err := x509.ParseCertificateRequest(csrDER)
			if err != nil || csr.CheckSignature() != nil || !slices.Equal(csr.DNSNames, names) {
				http.Error(w, "unreviewed CSR", 400)
				return
			}
			leaf := &x509.Certificate{SerialNumber: big.NewInt(int64(orders + 10)), DNSNames: csr.DNSNames, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().AddDate(0, 0, 90), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, AuthorityKeyId: root.SubjectKeyId}
			issued, err = x509.CreateCertificate(rand.Reader, leaf, root, csr.PublicKey, caKey)
			if err != nil {
				http.Error(w, "issuance failure", 400)
				return
			}
			write(200, order("valid"))
		case "/certificate":
			w.Header().Set("Content-Type", "application/pem-certificate-chain")
			_ = pem.Encode(w, &pem.Block{Type: "CERTIFICATE", Bytes: issued})
		default:
			kind, name, _ := strings.Cut(strings.TrimPrefix(req.URL.Path, "/"), "/")
			if !slices.Contains(names, name) {
				http.NotFound(w, req)
				return
			}
			token := "validation-" + name
			challenge := map[string]string{"type": "dns-01", "token": token, "url": server.URL + "/challenge/" + name, "status": "pending"}
			switch kind {
			case "authz":
				status := "pending"
				if valid[name] {
					status = "valid"
				}
				write(200, map[string]any{"status": status, "identifier": map[string]string{"type": "dns", "value": name}, "challenges": []any{challenge}})
			case "challenge":
				expected, _ := (&acme.Client{Key: accountKey}).DNS01ChallengeRecord(token)
				mu.Lock()
				actual := records["_acme-challenge."+name+"."]
				mu.Unlock()
				if actual != expected {
					http.Error(w, "DNS proof missing", 400)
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
	dir := t.TempDir()
	trust := filepath.Join(dir, "trust.pem")
	bundle := append([]byte(authority.CA), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})...)
	if err := os.WriteFile(trust, bundle, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", trust)
	t.Setenv("SSL_CERT_DIR", dir)
	profile := homeACMEProfile{Domain: domain, Directory: server.URL + "/directory", AccountKey: accountDER, DNS: dnsprovider.Binding{Server: listener.Addr().String(), Zone: zone, KeyName: keyName, Secret: secret}}
	if err := saveHomeACME(dir, profile); err != nil {
		t.Fatal(err)
	}
	p := &providerControl{dir: dir}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	first, err := p.issueHomeACME(ctx, domain, profile, false)
	if err != nil || !first.SystemTrust {
		t.Fatalf("initial trusted certificate failed: %v", err)
	}
	pair, err := tls.X509KeyPair([]byte(first.Leaf), []byte(first.LeafKey))
	if err != nil {
		t.Fatal(err)
	}
	var deployed atomic.Pointer[tls.Certificate]
	deployed.Store(&pair)
	endpoint := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	endpoint.TLS = &tls.Config{Certificates: []tls.Certificate{pair}, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		return deployed.Load(), nil
	}}
	endpoint.StartTLS()
	defer endpoint.Close()
	verifyEndpoint := func(cert household.Certificate) {
		t.Helper()
		names := []string{domain, "auth." + domain}
		if cert.PhotosName {
			names = append(names, "photos."+domain)
		}
		for _, host := range names {
			transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, endpoint.Listener.Addr().String())
			}}
			client := &http.Client{Transport: transport, Timeout: time.Second}
			response, err := client.Get("https://" + host)
			transport.CloseIdleConnections()
			if err != nil {
				t.Fatalf("system-trusted endpoint %s failed: %v", host, err)
			}
			response.Body.Close()
			if response.StatusCode != http.StatusNoContent ||
				!bytes.Equal(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: response.TLS.PeerCertificates[0].Raw}), []byte(cert.Leaf)) {
				t.Fatal("the endpoint did not present the reviewed certificate")
			}
		}
	}
	verifyEndpoint(first)
	var saved homeACMEProfile
	if err := readPrivateJSON(dir, homeACMEFile, &saved); err != nil || saved.AccountID != server.URL+"/account/1" {
		t.Fatalf("account identifier missing: %v", err)
	}
	unavailable.Store(true)
	outage, stop := context.WithTimeout(ctx, time.Second)
	_, renewalErr := p.issueHomeACME(outage, domain, saved, false)
	stop()
	if renewalErr == nil {
		t.Fatal("renewed while authority was unavailable")
	}
	verifyEndpoint(first)
	// The same chain must stop working after expiry even during an outage.
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", endpoint.Listener.Addr().String(), &tls.Config{
		ServerName: domain, Time: func() time.Time { return leaf.NotAfter.Add(time.Second) },
	})
	if err == nil {
		conn.Close()
		t.Fatal("expired certificate accepted")
	}
	var invalid x509.CertificateInvalidError
	if !errors.As(err, &invalid) || invalid.Reason != x509.Expired {
		t.Fatalf("expected expiry, got %v", err)
	}
	unavailable.Store(false)
	second, err := (&providerControl{dir: dir}).issueHomeACME(ctx, domain, saved, false)
	if err != nil || !second.SystemTrust || first.Leaf == second.Leaf || first.LeafKey == second.LeafKey {
		t.Fatalf("restarted issuer did not renew: %v", err)
	}
	renewed, err := tls.X509KeyPair([]byte(second.Leaf), []byte(second.LeafKey))
	if err != nil {
		t.Fatal(err)
	}
	deployed.Store(&renewed)
	verifyEndpoint(second)
	expanded, err := p.issueHomeACME(ctx, domain, saved, true)
	if err != nil || !expanded.PhotosName {
		t.Fatalf("reviewed Photos name could not be issued: %v", err)
	}
	expandedPair, err := tls.X509KeyPair([]byte(expanded.Leaf), []byte(expanded.LeafKey))
	if err != nil {
		t.Fatal(err)
	}
	deployed.Store(&expandedPair)
	verifyEndpoint(expanded)
	// A confirmed Photos rollback must leave the core issuer usable after
	// restart, without asking for or reusing the staged Photos expansion.
	deployed.Store(&renewed)
	verifyEndpoint(second)
	staged, err := json.Marshal(expanded)
	if err != nil || atomicWrite(filepath.Join(dir, nextHomeCertificateFile), staged) != nil {
		t.Fatal("could not stage Photos certificate", err)
	}
	reopened := &providerControl{dir: dir}
	if err := reopened.reconcilePhotosCertificateFailure(exec.Command("sh", "-c", "exit 74").Run()); err == nil {
		t.Fatal("confirmed rollback did not pause Photos")
	}
	var pending household.Certificate
	if err := readPrivateJSON(dir, nextHomeCertificateFile, &pending); err != nil || pending.Domain != "" {
		t.Fatal("confirmed rollback left a staged Photos leaf blocking core renewal", err)
	}
	coreRenewed, err := reopened.issueHomeACME(ctx, domain, saved, false)
	if err != nil || !coreRenewed.SystemTrust || coreRenewed.PhotosName || coreRenewed.Leaf == second.Leaf {
		t.Fatalf("core renewal after Photos rollback failed: %v", err)
	}
	corePair, err := tls.X509KeyPair([]byte(coreRenewed.Leaf), []byte(coreRenewed.LeafKey))
	if err != nil {
		t.Fatal(err)
	}
	deployed.Store(&corePair)
	verifyEndpoint(coreRenewed)
	orderMu.Lock()
	defer orderMu.Unlock()
	if accountRegistrations != 1 || orders != 4 {
		t.Fatalf("expected one account and four orders, got %d and %d", accountRegistrations, orders)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(records) != 0 {
		t.Fatal("validation records remained after renewal")
	}
}
