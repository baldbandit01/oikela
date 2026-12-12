// Package dnsprovider integrates an explicitly delegated DNS authority.
package dnsprovider

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/miekg/dns"
)

// Binding is a private RFC 2136 provider credential. Its secret belongs in
// protected credential storage, separate from household intent and history.
type Binding struct {
	Server, Zone, KeyName, Secret string
}

func NewBinding(server, zone, keyName, secret string) (Binding, error) {
	server = strings.TrimSpace(server)
	if _, _, err := net.SplitHostPort(server); err != nil {
		server = net.JoinHostPort(server, "53")
	}
	host, port, err := net.SplitHostPort(server)
	if err != nil || host == "" || port != "53" {
		return Binding{}, fmt.Errorf("enter a DNS server address on port 53")
	}
	zone, keyName = dns.Fqdn(strings.ToLower(zone)), dns.Fqdn(strings.ToLower(strings.TrimSpace(keyName)))
	if _, ok := dns.IsDomainName(zone); !ok || zone == "." {
		return Binding{}, fmt.Errorf("invalid DNS zone")
	}
	decoded, decodeErr := base64.StdEncoding.DecodeString(strings.TrimSpace(secret))
	if _, ok := dns.IsDomainName(keyName); !ok || keyName == "." || decodeErr != nil || len(decoded) < 32 {
		return Binding{}, fmt.Errorf("provide an HMAC-SHA256 DNS key name and base64 secret")
	}
	return Binding{Server: server, Zone: zone, KeyName: keyName, Secret: strings.TrimSpace(secret)}, nil
}

func (b Binding) exchange(ctx context.Context, msg *dns.Msg) (*dns.Msg, error) {
	msg.SetTsig(b.KeyName, dns.HmacSHA256, 300, time.Now().Unix())
	client := &dns.Client{
		Net:        "tcp",
		Timeout:    8 * time.Second,
		TsigSecret: map[string]string{b.KeyName: b.Secret},
	}
	reply, _, err := client.ExchangeContext(ctx, msg, b.Server)
	if err != nil || reply == nil || reply.IsTsig() == nil {
		return nil, fmt.Errorf("DNS provider did not return an authenticated response")
	}
	return reply, nil
}

func (b Binding) question(ctx context.Context, name string, kind uint16) (*dns.Msg, error) {
	query := new(dns.Msg).SetQuestion(name, kind)
	query.RecursionDesired = false
	reply, err := b.exchange(ctx, query)
	if err != nil {
		return nil, err
	}
	if !reply.Authoritative || (reply.Rcode != dns.RcodeSuccess && reply.Rcode != dns.RcodeNameError) {
		return nil, fmt.Errorf("DNS provider did not confirm authoritative access to the selected zone")
	}
	return reply, nil
}

func (b Binding) VerifyZone(ctx context.Context) error {
	reply, err := b.question(ctx, b.Zone, dns.TypeSOA)
	if err != nil {
		return err
	}
	for _, answer := range reply.Answer {
		if soa, ok := answer.(*dns.SOA); ok && strings.EqualFold(soa.Hdr.Name, b.Zone) {
			return nil
		}
	}
	return fmt.Errorf("DNS provider is not authoritative for the selected home domain")
}

func (b Binding) ChallengeName() string { return "_oikela-verify." + b.Zone }

func (b Binding) challenge(value string) *dns.TXT {
	return challengeRecord(b.ChallengeName(), value)
}

func challengeRecord(name, value string) *dns.TXT {
	return &dns.TXT{Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 60}, Txt: []string{value}}
}

// ReadChallenge distinguishes the exact operation-owned TXT record from an
// unrelated existing record. The caller persists the expected value before
// sending a write, so a lost response can be reconciled by authoritative readback.
func (b Binding) ReadChallenge(ctx context.Context, value string) (bool, error) {
	return b.readTXTChallenge(ctx, b.ChallengeName(), value)
}

func (b Binding) readTXTChallenge(ctx context.Context, name, value string) (bool, error) {
	reply, err := b.question(ctx, name, dns.TypeTXT)
	if err != nil {
		return false, err
	}
	if reply.Rcode == dns.RcodeNameError || len(reply.Answer) == 0 {
		return false, nil
	}
	if len(reply.Answer) == 1 {
		if record, ok := reply.Answer[0].(*dns.TXT); ok && strings.EqualFold(record.Hdr.Name, name) &&
			len(record.Txt) == 1 && record.Txt[0] == value {
			return true, nil
		}
	}
	return false, fmt.Errorf("a different DNS record already occupies the verification name")
}

func (b Binding) CreateChallenge(ctx context.Context, value string) error {
	return b.createTXTChallenge(ctx, b.ChallengeName(), value)
}

func (b Binding) createTXTChallenge(ctx context.Context, name, value string) error {
	exists, err := b.readTXTChallenge(ctx, name, value)
	if err != nil || exists {
		return err
	}
	record := challengeRecord(name, value)
	update := new(dns.Msg).SetUpdate(b.Zone)
	// Require the name to be unused, including any non-TXT record that was
	// inserted concurrently. Never replace an owner's existing DNS record.
	update.NameNotUsed([]dns.RR{record})
	update.Insert([]dns.RR{record})
	reply, err := b.exchange(ctx, update)
	if err != nil || reply.Rcode != dns.RcodeSuccess {
		return fmt.Errorf("DNS challenge creation was not confirmed; check the recorded challenge before retrying")
	}
	exists, err = b.readTXTChallenge(ctx, name, value)
	if err != nil || !exists {
		return fmt.Errorf("DNS challenge creation could not be verified")
	}
	return nil
}

func (b Binding) RemoveChallenge(ctx context.Context, value string) error {
	return b.removeTXTChallenge(ctx, b.ChallengeName(), value)
}

func (b Binding) removeTXTChallenge(ctx context.Context, name, value string) error {
	exists, err := b.readTXTChallenge(ctx, name, value)
	if err != nil || !exists {
		return err
	}
	record := challengeRecord(name, value)
	update := new(dns.Msg).SetUpdate(b.Zone)
	// The prerequisite matches the entire TXT RRset; a concurrent owner
	// modification cannot be deleted by this operation.
	update.Used([]dns.RR{dns.Copy(record)})
	update.Remove([]dns.RR{record})
	reply, err := b.exchange(ctx, update)
	if err != nil || reply.Rcode != dns.RcodeSuccess {
		return fmt.Errorf("DNS challenge cleanup was not confirmed; check the recorded challenge before retrying")
	}
	exists, err = b.readTXTChallenge(ctx, name, value)
	if err != nil || exists {
		return fmt.Errorf("DNS challenge cleanup could not be verified")
	}
	return nil
}

var acmeDNSValue = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// acmeChallengeName restricts DNS-01 to a reviewed, non-wildcard name inside
// the selected zone. This first adapter deliberately refuses CNAME delegation
// and conflicting TXT RRsets rather than overwriting an owner's challenge.
func (b Binding) acmeChallengeName(host, value string) (string, error) {
	host = dns.Fqdn(strings.ToLower(strings.TrimSpace(host)))
	name := "_acme-challenge." + host
	if _, ok := dns.IsDomainName(name); !ok || !dns.IsSubDomain(b.Zone, host) ||
		strings.Contains(host, "*") || !acmeDNSValue.MatchString(value) {
		return "", fmt.Errorf("invalid or out-of-scope ACME DNS challenge")
	}
	return name, nil
}

// CreateACMEChallenge writes only the exact reviewed DNS-01 TXT record. The
// operation owner must durably record the value before calling this method.
func (b Binding) CreateACMEChallenge(ctx context.Context, host, value string) error {
	name, err := b.acmeChallengeName(host, value)
	if err != nil {
		return err
	}
	return b.createTXTChallenge(ctx, name, value)
}

func (b Binding) RemoveACMEChallenge(ctx context.Context, host, value string) error {
	name, err := b.acmeChallengeName(host, value)
	if err != nil {
		return err
	}
	return b.removeTXTChallenge(ctx, name, value)
}

// EnsureIPv4 publishes one reviewed service binding inside the delegated
// zone. It preserves a pre-existing conflicting owner record and uses
// value-aware readback to recover an interrupted creation.
func (b Binding) EnsureIPv4(ctx context.Context, name string, address net.IP) error {
	name = dns.Fqdn(strings.ToLower(name))
	ipv4 := address.To4()
	if _, ok := dns.IsDomainName(name); !ok || !dns.IsSubDomain(b.Zone, name) || ipv4 == nil {
		return fmt.Errorf("the requested service address is outside the selected IPv4 DNS zone")
	}
	matches, err := b.readIPv4(ctx, name, ipv4)
	if err != nil || matches {
		return err
	}
	record := &dns.A{Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}, A: ipv4}
	alias := &dns.CNAME{Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeCNAME, Class: dns.ClassINET}}
	update := new(dns.Msg).SetUpdate(b.Zone)
	// The apex already owns NS and SOA records. Require only the address
	// and alias RRsets to be absent, preserving every other record type.
	update.RRsetNotUsed([]dns.RR{record, alias})
	update.Insert([]dns.RR{record})
	reply, err := b.exchange(ctx, update)
	if err != nil || reply.Rcode != dns.RcodeSuccess {
		return fmt.Errorf("service address publication was not confirmed; inspect the recorded binding before retrying")
	}
	matches, err = b.readIPv4(ctx, name, ipv4)
	if err != nil || !matches {
		return fmt.Errorf("the DNS provider did not confirm the published service address")
	}
	return nil
}

func (b Binding) readIPv4(ctx context.Context, name string, address net.IP) (bool, error) {
	reply, err := b.question(ctx, name, dns.TypeA)
	if err != nil {
		return false, err
	}
	if reply.Rcode == dns.RcodeNameError || len(reply.Answer) == 0 {
		return false, nil
	}
	if len(reply.Answer) == 1 {
		if record, ok := reply.Answer[0].(*dns.A); ok && strings.EqualFold(record.Hdr.Name, name) && record.A.Equal(address) {
			return true, nil
		}
	}
	return false, fmt.Errorf("this service name already points to a different DNS record")
}
