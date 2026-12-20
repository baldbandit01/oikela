package household

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSetupLoginResumesWithoutChangingPermanentPassword(t *testing.T) {
	for _, tc := range []struct {
		name       string
		fresh, mfa bool
	}{{"initial", true, false}, {"resume", false, false}, {"requires MFA", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			activation := strings.Repeat("a", 64) + "Aa9!"
			changes, sessions := 0, 0
			c := &http.Client{Transport: registryTransport(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "auth.example.test" || r.Header.Get("Authorization") != "Bearer fixture" {
					t.Fatal("unexpected login service")
				}
				var body string
				switch r.URL.Path {
				case "/v2/users/123":
					body = fmt.Sprintf(`{"user":{"userId":"123","state":"USER_STATE_ACTIVE","human":{"passwordChangeRequired":%t,"email":{"isVerified":true}}}}`, tc.fresh)
				case "/v2/settings/login":
					body = fmt.Sprintf(`{"settings":{"allowUsernamePassword":true,"allowLocalAuthentication":true,"forceMfa":%t}}`, tc.mfa)
				case "/v2/users/123/authentication_methods":
					body = `{"authMethodTypes":["AUTHENTICATION_METHOD_TYPE_PASSWORD"]}`
				case "/v2/users/123/password":
					changes++
					b, _ := io.ReadAll(r.Body)
					if r.Method != "POST" || !strings.Contains(string(b), `"currentPassword":"`+activation+`"`) {
						t.Fatal("missing activation confirmation")
					}
				case "/v2/sessions":
					sessions++
					body = `{"sessionId":"123","sessionToken":"fixture"}`
				default:
					t.Fatal("unexpected request")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			login := NewSetupLogin(c, "example.test", "fixture")
			err := login.Authenticate(t.Context(), "123", activation, "Chosen owner pass 1!")
			if tc.mfa {
				if !errors.Is(err, ErrPolicy) || changes != 0 || sessions != 0 {
					t.Fatal("additional factors must pause activation")
				}
			} else if err != nil || sessions != 1 || changes > 1 || (changes == 1) != tc.fresh {
				t.Fatal("unexpected password or session change", err)
			}
		})
	}
}

func TestSetupAuthorizationBindsCallback(t *testing.T) {
	const callback = "http://127.0.0.1:18794/auth/callback"
	const address = "https://auth.example.test/oauth/v2/authorize?client_id=controller&redirect_uri=" + callback + "&response_type=code&nonce=unique&state=expected&code_challenge_method=S256&code_challenge=challenge"
	for _, dest := range []string{callback + "?state=expected&code=valid", callback + "?state=wrong&code=valid", callback + "?state=expected&code=a&code=b", "https://other.test/auth/callback?state=expected&code=valid"} {
		c := &http.Client{Transport: registryTransport(func(r *http.Request) (*http.Response, error) {
			res := &http.Response{StatusCode: 200, Request: r, Header: http.Header{}, Body: http.NoBody}
			switch r.URL.Path {
			case "/oauth/v2/authorize":
				if r.Header.Get("Authorization") != "" {
					t.Fatal("service credential on redirect")
				}
				res.StatusCode = 302
				res.Header.Set("Location", "https://auth.example.test/ui/v2/login/login?authRequest=V2_123")
			case "/v2/oidc/auth_requests/V2_123":
				res.Body = io.NopCloser(strings.NewReader(`{"callbackUrl":"` + dest + `"}`))
			default:
				t.Fatal("followed an untrusted redirect")
			}
			return res, nil
		})}
		l := NewSetupLogin(c, "example.test", "fixture")
		l.id, l.session = "123", "session"
		_, err := l.Authorize(t.Context(), address, "controller", callback)
		if (err == nil) != (dest == callback+"?state=expected&code=valid") {
			t.Fatal("incorrect authorization decision")
		}
	}
}

func TestSetupLoginWaitsOnlyForTransientReads(t *testing.T) {
	for _, tc := range []struct {
		name, method      string
		status, wantCalls int
		cancel            bool
		want              error
	}{
		{"warming up", "GET", 503, 2, false, nil},
		{"denied", "GET", 403, 1, false, ErrSignInUnavailable},
		{"service unavailable", "GET", 502, 1, false, ErrSignInUnavailable},
		{"password denied", "POST", 401, 1, false, ErrLogin},
		{"no password replay", "POST", 503, 1, false, ErrLogin},
		{"cancelled", "GET", 503, 1, true, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			client := &http.Client{Transport: registryTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if tc.cancel {
					cancel()
				}
				status := tc.status
				if calls > 1 {
					status = 200
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			})}
			l := NewSetupLogin(client, "example.test", "fixture")
			var body any
			if tc.method == "POST" {
				body = map[string]string{"password": "fixture"}
			}
			if err := l.api(ctx, tc.method, "/v2/users/123", body, nil); !errors.Is(err, tc.want) || calls != tc.wantCalls {
				t.Fatalf("calls %d, error %v", calls, err)
			}
		})
	}
}
