package resident

import (
	"context"
	"time"

	"oikela/internal/household"
)

// Sample the reviewed endpoint for this owner request only. A responding
// service cannot advance protection or attest to access by an individual.
func (p *providerControl) photoAccess(ctx context.Context, domain string, probe func(context.Context, household.Certificate, string) error) string {
	const unknown = "Photos access is unconfirmed. Try opening a photo. If that fails, check the service before retrying the backup."
	var identity householdIdentity
	var cert household.Certificate
	if domain == "" || readPrivateJSON(p.dir, householdIdentityFile, &identity) != nil || identity.Domain != domain || identity.Address == "" ||
		readPrivateJSON(p.dir, householdCertificateFile, &cert) != nil || cert.Domain != domain {
		return unknown
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if probe(ctx, cert, identity.Address) != nil {
		return unknown
	}
	return "Photos is responding. Sign in and open a photo to confirm access. New photos still need a successful backup."
}
