package photos

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

//go:embed connect.sh
var connectScript string

var householdDomain = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,251}[a-z0-9]$`)

func ConnectScript(operation, domain, address, owner, password, clientID, clientSecret string, portal, systemTrust bool) (string, error) {
	ip, err := netip.ParseAddr(address)
	if err != nil || !ip.Is4() || !operationID.MatchString(operation) || !householdDomain.MatchString(domain) || owner == "" || len(password) < 32 || clientID == "" || clientSecret == "" {
		return "", fmt.Errorf("invalid reviewed Photos access settings")
	}
	admin, err := json.Marshal(map[string]string{"email": "owner@" + domain, "name": owner, "password": password})
	if err != nil {
		return "", err
	}
	config, err := json.Marshal(map[string]any{
		"oauth":           map[string]any{"enabled": true, "autoRegister": false, "autoLaunch": false, "buttonText": "Sign in with your household account", "issuerUrl": "https://auth." + domain, "clientId": clientID, "clientSecret": clientSecret, "scope": "openid email profile", "tokenEndpointAuthMethod": "client_secret_post"},
		"passwordLogin":   map[string]any{"enabled": false},
		"machineLearning": map[string]any{"enabled": false},
	})
	if err != nil {
		return "", err
	}
	var script strings.Builder
	script.WriteString("set -euo pipefail\numask 077\ncd /opt/oikela-household\n")
	fmt.Fprintf(&script, "OIKELA_OPERATION='%s'\nOIKELA_DOMAIN='%s'\nOIKELA_ADDRESS='%s'\ntest \"$(cat operation)\" = \"$OIKELA_OPERATION\"\n", operation, domain, ip.String())
	fmt.Fprintf(&script, "OIKELA_PORTAL='%t'\n", portal)
	fmt.Fprintf(&script, "OIKELA_SYSTEM_TRUST='%t'\n", systemTrust)
	fmt.Fprintf(&script, "printf '%%s' '%s' | base64 -d >.photos-admin.json.new\nprintf '%%s' '%s' | base64 -d >photos-config.json.new\n", base64.StdEncoding.EncodeToString(admin), base64.StdEncoding.EncodeToString(config))
	script.WriteString(connectScript)
	return script.String(), nil
}
