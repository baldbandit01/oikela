package resident

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/household"
)

func TestPhotoServiceIsSeparateFromProtection(t *testing.T) {
	p, access := syntheticHome(t, true)
	p.state.HomePreparation.Plan.Home.Domain = "home.test"
	p.state.HomeProtection = verifiedProtection(p.state.HomePreparation.Receipt, captureWindow{friday, friday}, friday)
	p.state.HomeProtection.Status = "interrupted"
	before := *p.state.HomeProtection
	page, _ := protectionViews(t, p, access)
	if !strings.Contains(page, "Photos access is unconfirmed") {
		t.Fatal("unknown service reported healthy")
	}
	for name, record := range map[string]string{
		householdIdentityFile:    `{"Domain":"home.test","Address":"192.0.2.1"}`,
		householdCertificateFile: `{"Domain":"home.test"}`,
	} {
		if err := atomicWrite(filepath.Join(p.dir, name), []byte(record)); err != nil {
			t.Fatal(err)
		}
	}
	for _, healthy := range []bool{true, false} {
		text := p.photoAccess(context.Background(), "home.test", func(ctx context.Context, c household.Certificate, address string) error {
			if _, ok := ctx.Deadline(); !ok || address != "192.0.2.1" || c.Domain != "home.test" {
				t.Fatal("unbounded or wrong probe")
			}
			if !healthy {
				return errors.New("private failure")
			}
			return nil
		})
		if healthy != strings.Contains(text, "Photos is responding") || strings.Contains(text, "private failure") || *p.state.HomeProtection != before {
			t.Fatal(text)
		}
	}
}
