package household

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"
)

const IdentityVersion = "v4.20.2"

//go:embed identity.sh
var identityScript string

var operationID = regexp.MustCompile(`^[a-f0-9]{24}$`)
var domainName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,251}[a-z0-9]$`)
var activationPassword = regexp.MustCompile(`^[a-f0-9]{64}Aa9!$`)

type IdentityBootstrap struct {
	Username, Activation           string
	ProvisionExpires, LoginExpires time.Time
}

func PrepareIdentityScript(operation, domain, address, owner string, certificate Certificate, bootstrap IdentityBootstrap, coreOnly bool) (string, error) {
	ip, err := netip.ParseAddr(address)
	if err != nil || !ip.Is4() || !operationID.MatchString(operation) || !domainName.MatchString(domain) || strings.ContainsAny(owner, "\r\n\x00") || bootstrap.Username != "owner@"+domain || !activationPassword.MatchString(bootstrap.Activation) {
		return "", fmt.Errorf("invalid reviewed household identity plan")
	}
	if _, err := certificate.Trust(domain); err != nil {
		return "", err
	}
	var script strings.Builder
	script.WriteString("set -euo pipefail\numask 077\n")
	fmt.Fprintf(&script, "OIKELA_CORE_ONLY=%t\n", coreOnly)
	fmt.Fprintf(&script, "OIKELA_SYSTEM_TRUST=%t\n", certificate.SystemTrust)
	encode := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }
	for _, field := range [][2]string{{"OIKELA_OPERATION", operation}, {"OIKELA_DOMAIN", domain}, {"OIKELA_ADDRESS", address}, {"OIKELA_OWNER_USERNAME", bootstrap.Username}, {"OIKELA_OWNER_NAME_ENV", "'" + strings.ReplaceAll(owner, "'", "\\'") + "'"}, {"OIKELA_ACTIVATION", bootstrap.Activation}, {"OIKELA_PROVISION_EXPIRATION", bootstrap.ProvisionExpires.UTC().Format(time.RFC3339)}, {"OIKELA_LOGIN_EXPIRATION", bootstrap.LoginExpires.UTC().Format(time.RFC3339)}} {
		fmt.Fprintf(&script, "%s=$(printf '%%s' '%s' | base64 -d)\n", field[0], encode(field[1]))
	}
	script.WriteString("cd /opt/oikela-household\ntest \"$(cat operation)\" = \"$OIKELA_OPERATION\"\ninstall -d -m 0700 identity\ncd identity\n")
	for _, file := range [][2]string{{"ca.pem", certificate.CA}, {"tls.pem", certificate.Leaf}, {"tls.key", certificate.LeafKey}} {
		if certificate.SystemTrust && file[0] == "ca.pem" {
			// Preserve the existing archive contract. The trust-mode marker
			// makes consumers use the current system store for HTTPS.
			script.WriteString("printf '%s\\n' system >ca.pem.new\n")
			continue
		}
		fmt.Fprintf(&script, "printf '%%s' '%s' | base64 -d >%s.new\n", encode(file[1]), file[0])
	}
	script.WriteString(identityScript)
	return script.String(), nil
}
