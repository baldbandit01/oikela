package dnsprovider

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func TestScopedChallengeUsesAuthenticatedPrerequisites(t *testing.T) {
	testScopedTXTChallenge(t, false)
}

func TestScopedACMEChallengeUsesAuthenticatedPrerequisites(t *testing.T) {
	testScopedTXTChallenge(t, true)
}

func testScopedTXTChallenge(t *testing.T, acme bool) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skip("sandbox blocks loopback integration")
	}
	if err != nil {
		t.Fatal(err)
	}
	const zone = "home.example."
	const keyName = "fixture-key."
	name := "_oikela-verify." + zone
	if acme {
		name = "_acme-challenge.auth." + zone
	}
	secret := base64.StdEncoding.EncodeToString(make([]byte, 32))
	binding := Binding{Server: listener.Addr().String(), Zone: zone, KeyName: keyName, Secret: secret}
	var mu sync.Mutex
	var value string
	var writes int
	started := make(chan struct{})
	server := &dns.Server{Listener: listener, Net: "tcp", TsigSecret: map[string]string{keyName: secret},
		NotifyStartedFunc: func() { close(started) },
		// The fixture implements the one permitted UPDATE operation itself.
		MsgAcceptFunc: func(header dns.Header) dns.MsgAcceptAction {
			if int(header.Bits>>11)&0xf == dns.OpcodeUpdate && header.Qdcount == 1 &&
				header.Ancount == 1 && header.Nscount == 1 && header.Arcount == 1 {
				return dns.MsgAccept
			}
			return dns.DefaultMsgAcceptFunc(header)
		}}
	server.Handler = dns.HandlerFunc(func(w dns.ResponseWriter, msg *dns.Msg) {
		mu.Lock()
		defer mu.Unlock()
		reply := new(dns.Msg).SetReply(msg)
		if w.TsigStatus() != nil || msg.IsTsig() == nil {
			reply.Rcode = dns.RcodeNotAuth
			_ = w.WriteMsg(reply)
			return
		}
		reply.Authoritative = true
		switch msg.Opcode {
		case dns.OpcodeQuery:
			if len(msg.Question) != 1 {
				reply.Rcode = dns.RcodeFormatError
				break
			}
			q := msg.Question[0]
			switch {
			case q.Name == zone && q.Qtype == dns.TypeSOA:
				reply.Answer = []dns.RR{&dns.SOA{Hdr: dns.RR_Header{Name: zone, Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: 60},
					Ns: "ns." + zone, Mbox: "hostmaster." + zone, Serial: 1}}
			case q.Name == name && q.Qtype == dns.TypeTXT:
				if value == "" {
					reply.Rcode = dns.RcodeNameError
				} else {
					reply.Answer = []dns.RR{challengeRecord(name, value)}
				}
			default:
				reply.Rcode = dns.RcodeRefused
			}
		case dns.OpcodeUpdate:
			writes++
			if len(msg.Question) != 1 || msg.Question[0].Name != zone ||
				len(msg.Answer) != 1 || len(msg.Ns) != 1 ||
				msg.Answer[0].Header().Name != name || msg.Ns[0].Header().Name != name {
				t.Error("unexpected update scope")
				reply.Rcode = dns.RcodeRefused
				break
			}
			prereq, write := msg.Answer[0], msg.Ns[0]
			record, ok := write.(*dns.TXT)
			if !ok || len(record.Txt) != 1 {
				t.Error("expected exact TXT record")
				reply.Rcode = dns.RcodeRefused
				break
			}
			switch write.Header().Class {
			case dns.ClassINET:
				if value != "" || prereq.Header().Class != dns.ClassNONE || prereq.Header().Rrtype != dns.TypeANY {
					t.Error("create did not require the name to be unused")
					reply.Rcode = dns.RcodeYXDomain
				} else {
					value = record.Txt[0]
				}
			case dns.ClassNONE:
				before, ok := prereq.(*dns.TXT)
				if !ok || before.Hdr.Class != dns.ClassINET || len(before.Txt) != 1 ||
					before.Txt[0] != value || record.Txt[0] != value {
					t.Error("delete did not require the exact owned record")
					reply.Rcode = dns.RcodeNXRrset
				} else {
					value = ""
				}
			default:
				t.Error("unexpected DNS operation")
				reply.Rcode = dns.RcodeRefused
			}
		default:
			reply.Rcode = dns.RcodeRefused
		}
		reply.SetTsig(keyName, dns.HmacSHA256, 300, time.Now().Unix())
		_ = w.WriteMsg(reply)
	})
	go func() { _ = server.ActivateAndServe() }()
	t.Cleanup(func() { _ = server.Shutdown() })
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("fixture did not start")
	}
	ctx := t.Context()
	if err := binding.VerifyZone(ctx); err != nil {
		t.Fatal(err)
	}
	challenge := "operation-owned-challenge"
	create, remove := binding.CreateChallenge, binding.RemoveChallenge
	if acme {
		challenge = strings.Repeat("a", 43)
		create = func(ctx context.Context, value string) error {
			return binding.CreateACMEChallenge(ctx, "auth."+zone, value)
		}
		remove = func(ctx context.Context, value string) error {
			return binding.RemoveACMEChallenge(ctx, "auth."+zone, value)
		}
		for _, host := range []string{"other.example.", "*.home.example.", "home.example.other."} {
			if err := binding.CreateACMEChallenge(ctx, host, challenge); err == nil {
				t.Fatalf("accepted out-of-scope or unsupported challenge %s", host)
			}
		}
		if err := create(ctx, "not-a-valid-value"); err == nil {
			t.Fatal("accepted malformed ACME DNS value")
		}
	}
	if err := create(ctx, challenge); err != nil {
		t.Fatal(err)
	}
	if err := create(ctx, challenge); err != nil {
		t.Fatal("repeat should recover the already-confirmed change:", err)
	}
	if err := remove(ctx, challenge); err != nil {
		t.Fatal(err)
	}
	if err := remove(ctx, challenge); err != nil {
		t.Fatal("repeat should confirm absence:", err)
	}
	mu.Lock()
	value = "owner-record"
	mu.Unlock()
	if err := create(ctx, challenge); err == nil || !strings.Contains(err.Error(), "different DNS record") {
		t.Fatal("existing DNS record should be preserved")
	}
	mu.Lock()
	defer mu.Unlock()
	if value != "owner-record" || writes != 2 {
		t.Fatalf("unrelated record was modified or unexpected writes issued: %d", writes)
	}
}

func TestBindingRequiresScopedCredential(t *testing.T) {
	secret := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if _, err := NewBinding("192.0.2.1:53", "home.example", "key.example", secret); err != nil {
		t.Fatal(err)
	}
	for _, malformed := range []string{"no-secret", "AAAA"} {
		if _, err := NewBinding("192.0.2.1", "home.example", "key.example", malformed); err == nil {
			t.Fatal("invalid credential accepted")
		}
	}
}
