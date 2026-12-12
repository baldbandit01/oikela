package resident

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"

	"oikela/internal/dnsprovider"
)

const assignedHomeAddressFile = "assigned-home-address.json"

// Assigned address material comes from a provider chosen by the household.
// It is bound to one exact namespace with distinct service and validation DNS.
type assignedHomeAddress struct {
	Domain, Provider, Directory, Terms, ValidationResolver string
	PrivateDNS, ValidationDNS                              dnsprovider.Binding
}

func (a assignedHomeAddress) valid() bool {
	domain, valid := normalizeHomeDomain(a.Domain)
	if !valid || domain != a.Domain || !validHomeName(a.Provider, 80) || !validACMEURL(a.Directory) ||
		(a.Terms != "" && !validACMEURL(a.Terms)) ||
		(a.PrivateDNS.KeyName == a.ValidationDNS.KeyName && a.PrivateDNS.Secret == a.ValidationDNS.Secret) {
		return false
	}
	if a.ValidationResolver != "" {
		if _, err := netip.ParseAddr(a.ValidationResolver); err != nil {
			return false
		}
	}
	for _, binding := range []dnsprovider.Binding{a.PrivateDNS, a.ValidationDNS} {
		reviewed, err := dnsprovider.NewBinding(binding.Server, domain, binding.KeyName, binding.Secret)
		if err != nil || reviewed != binding {
			return false
		}
	}
	return true
}

func loadAssignedHomeAddress(dir string) (assignedHomeAddress, error) {
	var address assignedHomeAddress
	if err := readPrivateJSON(dir, assignedHomeAddressFile, &address); err != nil {
		return address, err
	}
	if address.Domain != "" && !address.valid() {
		return assignedHomeAddress{}, fmt.Errorf("the assigned home address configuration requires recovery")
	}
	return address, nil
}

// EnrollAssignedHomeAddress installs an exact provider-issued assignment on
// a prepared controller. No validation, service DNS, or CA requests are made
// until its owner chooses the address in guided setup.
func EnrollAssignedHomeAddress(dir string, input io.Reader) error {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return fmt.Errorf("use the existing private controller state directory")
	}
	raw, err := io.ReadAll(io.LimitReader(input, 16385))
	if err != nil || len(raw) > 16384 {
		return fmt.Errorf("invalid assigned address configuration size")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var address assignedHomeAddress
	if err := decoder.Decode(&address); err != nil || !address.valid() {
		return fmt.Errorf("provide one reviewed provider assignment with separate scoped DNS bindings")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("unexpected data after the assigned address configuration")
	}
	lock, err := claimLock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	current, err := loadAssignedHomeAddress(dir)
	if err != nil {
		return err
	}
	if current.Domain != "" && current != address {
		return fmt.Errorf("an existing provider assignment requires reconciliation")
	}
	if current == address {
		return nil
	}
	return atomicWrite(filepath.Join(dir, assignedHomeAddressFile), raw)
}

func persistAssignedACME(dir string, address assignedHomeAddress) error {
	var profile homeACMEProfile
	if err := readPrivateJSON(dir, homeACMEFile, &profile); err != nil {
		return err
	}
	if profile.Domain != "" {
		if profile.Domain == address.Domain && profile.Directory == address.Directory && profile.Terms == address.Terms &&
			profile.DNS == address.ValidationDNS && profile.ValidationResolver == address.ValidationResolver {
			return nil
		}
		return fmt.Errorf("a different certificate authority connection is already recorded")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	privateKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	return saveHomeACME(dir, homeACMEProfile{
		Domain: address.Domain, Directory: address.Directory, Terms: address.Terms, AccountKey: privateKey,
		DNS: address.ValidationDNS, ValidationResolver: address.ValidationResolver,
	})
}
