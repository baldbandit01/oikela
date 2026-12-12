package household

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"
)

func TestHouseholdLeafRenewalKeepsAuthorityAndNames(t *testing.T) {
	now := time.Now()
	first, err := NewCertificate("test.oikela.test", now)
	if err != nil {
		t.Fatal(err)
	}
	next, err := first.Renew(now)
	if err != nil {
		t.Fatal(err)
	}
	if first.CA != next.CA || first.CAKey != next.CAKey || first.Leaf == next.Leaf || first.LeafKey == next.LeafKey {
		t.Fatal("renewal must keep only the authority and rotate the leaf keypair")
	}
	rootBlock, _ := pem.Decode([]byte(next.CA))
	leafBlock, _ := pem.Decode([]byte(next.Leaf))
	root, err := x509.ParseCertificate(rootBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(leafBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(leaf.AuthorityKeyId) == 0 || !bytes.Equal(leaf.AuthorityKeyId, root.SubjectKeyId) {
		t.Fatal("strict TLS consumers require the leaf authority key identifier to match the saved root")
	}
	if _, err := next.Trust("test.oikela.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := next.Trust("another.oikela.test"); err == nil {
		t.Fatal("a different home must never adopt the certificate")
	}
	if next.NeedsRenewal(now) || !next.NeedsRenewal(now.AddDate(0, 3, 0)) {
		t.Fatal("renewal window did not respect certificate life")
	}
}

func TestHouseholdSystemTrustDoesNotAcceptPrivateAuthority(t *testing.T) {
	now := time.Now()
	cert, err := NewCertificate("test.oikela.test", now)
	if err != nil {
		t.Fatal(err)
	}
	cert.SystemTrust = true
	if _, err := cert.Trust(cert.Domain); err == nil {
		t.Fatal("system trust accepted a supplied private authority")
	}
	cert.CA, cert.CAKey = "", ""
	if _, err := cert.Trust(cert.Domain); err == nil {
		t.Fatal("system trust accepted an unknown authority")
	}
	if _, err := cert.Renew(now); err == nil {
		t.Fatal("system-trusted certificate was accepted by the private renewal path")
	}
}
