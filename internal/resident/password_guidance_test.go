package resident

import (
	"bytes"
	"strings"
	"testing"
)

func TestOwnerAndRecoveryPagesExplainPasswordRoles(t *testing.T) {
	t.Run("home-owner", func(t *testing.T) {
		model := struct {
			Header                                  homeHeader
			Home, Username, Activation, CSRF, Error string
			SystemTrust                             bool
		}{
			Header:     homeHeader{Name: "Cedar House", Status: "preparing"},
			Home:       "Cedar House",
			Username:   "owner",
			Activation: "fixture-activation-only",
			CSRF:       "fixture-csrf",
		}
		var output bytes.Buffer
		if err := setupCheckpoint.ExecuteTemplate(&output, "home-owner", model); err != nil {
			t.Fatal(err)
		}
		html := output.String()
		for _, want := range []string{
			`aria-labelledby="password-roles-title"`,
			"Which password is which",
			"Everyday owner password:",
			"Cedar House’s sign-in page for daily household access.",
			"Oikela setup never asks for it.",
			"Independent recovery password:",
			"separate password to reach the Oikela controller if household sign-in is unavailable.",
			"one-time activation password below",
			"temporary setup recovery password (keep it until the Welcome page confirms it has been retired)",
			"Keep your temporary setup recovery password until the Welcome page confirms it has been retired.",
			"backup-service password from storage setup",
		} {
			if !strings.Contains(html, want) {
				t.Fatalf("home-owner missing expected password guidance %q", want)
			}
		}
		if strings.Contains(html, "until Oikela confirms your new independent recovery access") {
			t.Fatal("home-owner still contains ambiguous setup recovery retirement phrasing")
		}
	})

	for _, tc := range []struct {
		name             string
		trial, confirmed bool
		wants            []string
	}{
		{
			name:  "home-recovery-setup",
			trial: false,
			wants: []string{
				"Your everyday password belongs on your household sign-in page.",
				"temporary setup recovery password (keep it until the Welcome page confirms it has been retired)",
				"backup-service password from storage setup",
			},
		},
		{
			name:  "home-recovery-trial",
			trial: true,
			wants: []string{
				"Enter the independent recovery password you saved once more",
				"This check works independently of household sign-in.",
			},
		},
		{
			name:      "home-recovery-confirmed",
			confirmed: true,
			wants: []string{
				"Keep your temporary setup password until the Welcome page confirms it has been retired after backup verification and startup confirmation.",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			err := setupCheckpoint.ExecuteTemplate(&output, "home-recovery", struct {
				Header           homeHeader
				CSRF, Error      string
				Trial, Confirmed bool
			}{
				Header:    homeHeader{Name: "Cedar House", Status: "preparing"},
				CSRF:      "fixture-csrf",
				Trial:     tc.trial,
				Confirmed: tc.confirmed,
			})
			if err != nil {
				t.Fatal(err)
			}
			html := output.String()
			for _, want := range tc.wants {
				if !strings.Contains(html, want) {
					t.Fatalf("%s missing expected guidance %q", tc.name, want)
				}
			}
		})
	}
}
