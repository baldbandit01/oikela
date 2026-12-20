//go:build oikela_management_research

package household

import (
	"context"
	"fmt"
	"strings"
)

type ManagementClientResearch struct{ ID, Secret string }

// Register a separate confidential HTTPS client under fresh, owner-authorized
// provider access. Preserve the native installer application's callbacks and
// the administrator's issuer/subject; never relink by matching email.
func (r Registry) RegisterManagementResearch(ctx context.Context, operation, domain, project, origin string, recorded ManagementClientResearch) (ManagementClientResearch, error) {
	if !operationID.MatchString(operation) || !providerID.MatchString(project) || r.Issuer != "https://auth."+domain || strings.TrimSpace(r.Token) == "" || !researchPortalOrigin(PortalConfig{Domain: domain, ControllerOrigin: origin}) {
		return ManagementClientResearch{}, fmt.Errorf("verify the household project and exact HTTPS callback before migration")
	}
	if _, err := r.project(ctx, "Oikela household "+operation[:8], project); err != nil {
		return ManagementClientResearch{}, err
	}
	id, secret, err := r.app(ctx, project, "Oikela Management", "OIDC_APP_TYPE_WEB", "OIDC_AUTH_METHOD_TYPE_POST", []string{origin + "/auth/callback"}, recorded.ID, recorded.Secret)
	return ManagementClientResearch{ID: id, Secret: secret}, err
}
