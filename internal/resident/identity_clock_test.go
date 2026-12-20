package resident

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"oikela/internal/household"
)

// Model a provider enforcing the saved deadlines. The provider, not the
// controller clock, decides when to reject each credential.
func TestIdentityCredentialBoundaries(t *testing.T) {
	const domain = "example.test"
	start := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	b := newIdentityBootstrap(domain, strings.Repeat("a", 64), start)
	if b.ProvisionExpires.Sub(start) != 2*time.Hour || b.LoginExpires.Sub(start) != 366*24*time.Hour {
		t.Fatal("unexpected setup or calendar-year expiry")
	}
	now := b.ProvisionExpires.Add(-time.Second)
	reads, sessions := 0, 0
	client := &http.Client{Transport: portalTestTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "auth."+domain {
			t.Fatal("wrong service")
		}
		status := 200
		var body string
		switch r.Header.Get("Authorization") {
		case "Bearer provisioning":
			if r.URL.Path != "/management/v1/users/_search" || r.Method != "POST" {
				t.Fatal("unexpected registration mutation")
			}
			reads++
			if !now.Before(b.ProvisionExpires) {
				status = 401
			} else {
				body = `{"result":[{"id":"123","userName":"owner@example.test","state":"USER_STATE_ACTIVE","human":{}},{"id":"456","userName":"oikela-setup","state":"USER_STATE_ACTIVE","machine":{}}]}`
			}
		case "Bearer login", "Bearer replacement":
			if !now.Before(b.LoginExpires) && r.Header.Get("Authorization") == "Bearer login" {
				if r.Method != "GET" || r.URL.Path != "/v2/users/123" {
					t.Fatal("password sent after service denial")
				}
				status = 401
				break
			}
			switch r.URL.Path {
			case "/v2/users/123":
				body = `{"user":{"userId":"123","state":"USER_STATE_ACTIVE","human":{"email":{"isVerified":true}}}}`
			case "/v2/settings/login":
				body = `{"settings":{"allowUsernamePassword":true,"allowLocalAuthentication":true}}`
			case "/v2/users/123/authentication_methods":
				body = `{"authMethodTypes":["AUTHENTICATION_METHOD_TYPE_PASSWORD"]}`
			case "/v2/sessions":
				sessions++
				body = `{"sessionId":"123","sessionToken":"fixture"}`
			default:
				t.Fatal("unexpected identity or password change")
			}
		default:
			t.Fatal("wrong service credential")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	registry := household.Registry{Client: client, Issuer: "https://auth." + domain, Token: "provisioning"}
	pause := errors.New("fixture pause after recording owner")
	recorded := household.Clients{}
	saves := 0
	register := func() error {
		_, err := registry.Register(t.Context(), "0123456789abcdef01234567", b.Username, domain, "http://127.0.0.1:18794/auth/callback", recorded, true, func(c household.Clients) error { saves++; recorded = c; return pause })
		return err
	}
	if !errors.Is(register(), pause) || recorded.Owner != "123" || recorded.SetupUser != "456" {
		t.Fatal("owner checkpoint missing")
	}
	for _, instant := range []time.Time{b.ProvisionExpires, b.ProvisionExpires.Add(time.Second)} {
		now = instant
		if register() == nil || saves != 1 {
			t.Fatal("rejected registration changed the checkpoint")
		}
	}
	if reads != 3 {
		t.Fatal("unexpected registration retries")
	}
	signIn := func(token string) error {
		return household.NewSetupLogin(client, domain, token).Authenticate(t.Context(), recorded.Owner, b.Activation, "synthetic permanent password")
	}
	if signIn("login") != nil {
		t.Fatal("provisioning expiry broke independent sign-in")
	}
	now = b.LoginExpires.Add(-time.Second)
	if signIn("login") != nil {
		t.Fatal("early login failure")
	}
	for _, instant := range []time.Time{b.LoginExpires, b.LoginExpires.Add(time.Second)} {
		now = instant
		if !errors.Is(signIn("login"), household.ErrSignInUnavailable) || sessions != 2 {
			t.Fatal("service denial misreported or password replayed")
		}
	}
	if signIn("replacement") != nil || sessions != 3 {
		t.Fatal("accepted replacement credential failed")
	}
}
