// Package household implements the private access integration for a household.
package household

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"time"
)

type Certificate struct {
	Domain                   string
	CA, CAKey, Leaf, LeafKey string
	SystemTrust              bool `json:",omitempty"`
	PhotosName               bool `json:",omitempty"`
}

func certificateSerial() (*big.Int, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err == nil && serial.Sign() == 0 {
		serial.SetInt64(1)
	}
	return serial, err
}

func certPEM(kind string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}))
}

func NewCertificate(domain string, now time.Time) (Certificate, error) {
	if !domainName.MatchString(domain) {
		return Certificate{}, fmt.Errorf("invalid household certificate domain")
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Certificate{}, err
	}
	serial, err := certificateSerial()
	if err != nil {
		return Certificate{}, err
	}
	ca := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: domain + " private household CA"}, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(5, 0, 0), BasicConstraintsValid: true, IsCA: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return Certificate{}, err
	}
	caPK, err := x509.MarshalPKCS8PrivateKey(caKey)
	if err != nil {
		return Certificate{}, err
	}
	return (Certificate{Domain: domain, CA: certPEM("CERTIFICATE", caDER), CAKey: certPEM("PRIVATE KEY", caPK)}).Renew(now)
}

func (c Certificate) NeedsRenewal(now time.Time) bool {
	block, _ := pem.Decode([]byte(c.Leaf))
	if block == nil {
		return false
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	return err == nil && (len(leaf.AuthorityKeyId) == 0 || leaf.NotAfter.Before(now.AddDate(0, 0, 21)))
}

// Renew issues a new leaf with the same household CA and exact DNS names.
func (c Certificate) Renew(now time.Time) (Certificate, error) {
	if c.SystemTrust {
		return Certificate{}, fmt.Errorf("the household certificate must be renewed through its issuer")
	}
	caBlock, _ := pem.Decode([]byte(c.CA))
	keyBlock, _ := pem.Decode([]byte(c.CAKey))
	if caBlock == nil || keyBlock == nil || !domainName.MatchString(c.Domain) {
		return Certificate{}, fmt.Errorf("invalid household certificate authority")
	}
	ca, err := x509.ParseCertificate(caBlock.Bytes)
	if err != nil || !ca.IsCA || len(ca.SubjectKeyId) == 0 || !now.Before(ca.NotAfter) {
		return Certificate{}, fmt.Errorf("household certificate authority requires recovery")
	}
	rawKey, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return Certificate{}, err
	}
	caKey, ok := rawKey.(*ecdsa.PrivateKey)
	if !ok || !caKey.PublicKey.Equal(ca.PublicKey) {
		return Certificate{}, fmt.Errorf("household certificate authority key did not match")
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Certificate{}, err
	}
	serial, err := certificateSerial()
	if err != nil {
		return Certificate{}, err
	}
	end := now.AddDate(0, 3, 0)
	if ca.NotAfter.Before(end) {
		end = ca.NotAfter
	}
	leaf := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: c.Domain}, DNSNames: []string{c.Domain, "auth." + c.Domain, "photos." + c.Domain}, NotBefore: now.Add(-5 * time.Minute), NotAfter: end, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, AuthorityKeyId: ca.SubjectKeyId}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		return Certificate{}, err
	}
	pk, err := x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		return Certificate{}, err
	}
	c.Leaf, c.LeafKey = certPEM("CERTIFICATE", der), certPEM("PRIVATE KEY", pk)
	if _, err := c.Trust(c.Domain); err != nil {
		return Certificate{}, err
	}
	return c, nil
}

func (c Certificate) Trust(domain string) (*x509.CertPool, error) {
	if c.Domain != domain || !domainName.MatchString(domain) {
		return nil, fmt.Errorf("the saved household certificate belongs to a different domain")
	}
	roots, err := householdRoots(c.SystemTrust, c.CA)
	if err != nil {
		return nil, err
	}
	if c.SystemTrust && c.CAKey != "" {
		return nil, fmt.Errorf("unexpected private authority key in system-trusted certificate")
	}
	if err := c.verifyChain(roots); err != nil {
		return nil, err
	}
	return roots, nil
}

func householdRoots(systemTrust bool, privateCA string) (*x509.CertPool, error) {
	if systemTrust {
		if privateCA != "" {
			return nil, fmt.Errorf("system trust requires the system certificate authorities")
		}
		return x509.SystemCertPool()
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(privateCA)) {
		return nil, fmt.Errorf("the household certificate authority could not be read")
	}
	return roots, nil
}

func (c Certificate) verifyChain(roots *x509.CertPool) error {
	pair, err := tls.X509KeyPair([]byte(c.Leaf), []byte(c.LeafKey))
	if err != nil {
		return err
	}
	if !c.SystemTrust && len(pair.Certificate) != 1 {
		return fmt.Errorf("unexpected private household certificate chain")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return err
	}
	intermediates := x509.NewCertPool()
	for _, der := range pair.Certificate[1:] {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return err
		}
		intermediates.AddCert(cert)
	}
	names := []string{c.Domain, "auth." + c.Domain}
	if !c.SystemTrust || c.PhotosName {
		names = append(names, "photos."+c.Domain)
	}
	for _, name := range names {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: intermediates, DNSName: name}); err != nil {
			return fmt.Errorf("the household certificate is not valid for %s", name)
		}
	}
	return nil
}
