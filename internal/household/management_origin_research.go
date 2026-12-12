//go:build oikela_management_research

package household

func researchPortalOrigin(config PortalConfig) bool {
	return domainName.MatchString(config.Domain) && config.ControllerOrigin == "https://manage."+config.Domain
}
