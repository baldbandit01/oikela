package resident

import (
	"context"
	"encoding/base64"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/miekg/dns"
	"oikela/internal/dnsprovider"
)

func TestACMEChallengeSurvivesRestartUntilExactDNSCleanup(t *testing.T) {
	listener := loopbackTestListener(t)
	const zone = "home.example."
	const host = "auth.home.example"
	const name = "_acme-challenge." + host + "."
	const key = "test-key."
	const value = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	secret := base64.StdEncoding.EncodeToString(make([]byte, 32))
	var mu sync.Mutex
	var record string
	server := &dns.Server{
		Listener:   listener,
		Net:        "tcp",
		TsigSecret: map[string]string{key: secret},
		MsgAcceptFunc: func(h dns.Header) dns.MsgAcceptAction {
			if int(h.Bits>>11)&0xf == dns.OpcodeUpdate && h.Qdcount == 1 && h.Ancount == 1 && h.Nscount == 1 {
				return dns.MsgAccept
			}
			return dns.DefaultMsgAcceptFunc(h)
		},
	}
	server.Handler = dns.HandlerFunc(func(w dns.ResponseWriter, request *dns.Msg) {
		mu.Lock()
		defer mu.Unlock()
		reply := new(dns.Msg).SetReply(request)
		reply.Authoritative = true
		signed := request.IsTsig() != nil && w.TsigStatus() == nil
		switch request.Opcode {
		case dns.OpcodeQuery:
			if len(request.Question) != 1 || request.Question[0].Name != name {
				reply.Rcode = dns.RcodeRefused
			} else if record != "" && request.Question[0].Qtype == dns.TypeTXT {
				reply.Answer = []dns.RR{&dns.TXT{Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeTXT, Class: dns.ClassINET}, Txt: []string{record}}}
			} else {
				reply.Rcode = dns.RcodeNameError
			}
		case dns.OpcodeUpdate:
			if !signed || len(request.Question) != 1 || len(request.Answer) != 1 || len(request.Ns) != 1 {
				reply.Rcode = dns.RcodeRefused
				break
			}
			change, ok := request.Ns[0].(*dns.TXT)
			if request.Question[0].Name != zone || !ok || change.Hdr.Name != name || len(change.Txt) != 1 {
				reply.Rcode = dns.RcodeRefused
				break
			}
			switch {
			case change.Hdr.Class == dns.ClassINET && record == "" && request.Answer[0].Header().Class == dns.ClassNONE:
				record = change.Txt[0]
			case change.Hdr.Class == dns.ClassNONE && change.Txt[0] == record:
				owned, ok := request.Answer[0].(*dns.TXT)
				if !ok || len(owned.Txt) != 1 || owned.Txt[0] != record {
					reply.Rcode = dns.RcodeNXRrset
					break
				}
				record = ""
			default:
				reply.Rcode = dns.RcodeRefused
			}
		default:
			reply.Rcode = dns.RcodeRefused
		}
		if signed {
			reply.SetTsig(key, dns.HmacSHA256, 300, time.Now().Unix())
		}
		_ = w.WriteMsg(reply)
	})
	started := make(chan struct{})
	server.NotifyStartedFunc = func() { close(started) }
	go func() { _ = server.ActivateAndServe() }()
	t.Cleanup(func() { _ = server.Shutdown() })
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("loopback DNS fixture did not start")
	}
	address := listener.Addr().String()
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", address)
	}}
	binding := dnsprovider.Binding{Server: address, Zone: zone, KeyName: key, Secret: secret}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := (acmeDNSPublisher{dir: dir, binding: binding, resolver: resolver}).Publish(ctx, host, value); err != nil {
		t.Fatal(err)
	}
	var pending acmeChallengeRecord
	if err := readPrivateJSON(dir, pendingACMEChallengeFile, &pending); err != nil || pending.Host != host || pending.Value != value {
		t.Fatalf("challenge ownership was not recorded: %v", err)
	}
	restarted := acmeDNSPublisher{dir: dir, binding: binding, resolver: resolver}
	otherBinding := restarted
	otherBinding.binding.KeyName = "different-key."
	if err := otherBinding.reconcile(ctx); err == nil {
		t.Fatal("recovery accepted a different DNS binding")
	}
	if err := restarted.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if record != "" {
		t.Fatal("the exact challenge was not removed after restart")
	}
	pending = acmeChallengeRecord{}
	if err := readPrivateJSON(dir, pendingACMEChallengeFile, &pending); err != nil || pending.Host != "" {
		t.Fatalf("challenge ownership remains after cleanup: %v", err)
	}
}
