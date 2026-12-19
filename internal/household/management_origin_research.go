//go:build oikela_management_research

package household

import (
	"net/url"
	"strconv"
)

func researchPortalOrigin(config PortalConfig) bool {
	u, err := url.Parse(config.ControllerOrigin)
	if err != nil || !domainName.MatchString(config.Domain) || u.Scheme != "https" || u.Hostname() != "manage."+config.Domain || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 || port == 443 {
			return false
		}
	} else if u.Host != "manage."+config.Domain {
		return false
	}
	return u.String() == config.ControllerOrigin
}

func researchRegistryOrigin(registry Registry, domain, origin string) bool {
	return registry.ControllerOrigin == origin && researchPortalOrigin(PortalConfig{Domain: domain, ControllerOrigin: origin})
}
