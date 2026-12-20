//go:build !oikela_management_research

package household

func researchPortalOrigin(PortalConfig) bool { return false }

func researchRegistryOrigin(Registry, string, string) bool { return false }
