package household

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type registryTransport func(*http.Request) (*http.Response, error)

func (f registryTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRegisterPhotosRechecksRecordedProjectAndSavesClient(t *testing.T) {
	const operation = "abcdef0123456789abcdef01"
	const domain = "home.example.test"
	recorded := Clients{Project: "42", Owner: "21", ControllerID: "controller", PortalID: "portal"}
	for _, mismatch := range []bool{true, false} {
		calls := 0
		transport := registryTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Header.Get("Authorization") != "Bearer synthetic-owner-token" {
				t.Fatal("registration did not use separately supplied authorization")
			}
			body := ""
			switch r.URL.Path {
			case "/management/v1/projects/_search":
				body = `{"result":[{"id":"42","name":"Oikela household abcdef01","state":"PROJECT_STATE_ACTIVE"}]}`
				if mismatch {
					body = strings.Replace(body, "42", "43", 1)
				}
			case "/management/v1/projects/42/apps/_search":
				body = `{"result":[]}`
			case "/management/v1/projects/42/apps/oidc":
				body = `{"appId":"50","clientId":"photos-client","clientSecret":"synthetic-app-secret"}`
			default:
				t.Fatalf("unexpected endpoint %s", r.URL.Path)
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})
		r := Registry{Issuer: "https://auth." + domain, Token: "synthetic-owner-token", Client: &http.Client{Transport: transport}}
		saved := false
		state, err := r.RegisterPhotos(context.Background(), operation, domain, recorded, func(value Clients) error {
			saved = true
			if value.PhotosID != "photos-client" || value.PhotosSecret != "synthetic-app-secret" || value.PortalID != recorded.PortalID {
				t.Fatal("optional registration changed the core identity")
			}
			return nil
		})
		if mismatch {
			if err == nil || calls != 1 || saved {
				t.Fatal("registration proceeded after the recorded project changed")
			}
		} else if err != nil || calls != 3 || !saved || state.PhotosID != "photos-client" {
			t.Fatalf("optional registration failed: %v", err)
		}
	}
}

func TestRegisterPhotosResumesExistingWebClientWithOmittedDefault(t *testing.T) {
	const operation = "abcdef0123456789abcdef01"
	const domain = "home.example.test"
	const savedSecret = "already-saved-photos-secret"
	state := Clients{Project: "42", Owner: "21", ControllerID: "controller", PortalID: "portal", PhotosID: "photos-client", PhotosSecret: savedSecret}
	for _, test := range []struct {
		appType   string
		wantError bool
	}{
		{"", false}, {`,"appType":"OIDC_APP_TYPE_NATIVE"`, true},
	} {
		registry := Registry{Issuer: "https://auth." + domain, Token: "fixture-token", Client: &http.Client{Transport: registryTransport(func(r *http.Request) (*http.Response, error) {
			var body string
			switch r.URL.Path {
			case "/management/v1/projects/_search":
				body = `{"result":[{"id":"42","name":"Oikela household abcdef01","state":"PROJECT_STATE_ACTIVE"}]}`
			case "/management/v1/projects/42/apps/_search":
				body = `{"result":[{"id":"50","name":"Oikela Photos","state":"APP_STATE_ACTIVE","oidcConfig":{"clientId":"photos-client","authMethodType":"OIDC_AUTH_METHOD_TYPE_POST","redirectUris":["https://photos.home.example.test/auth/login","https://photos.home.example.test/user-settings"]` + test.appType + `}}]}`
			default:
				t.Fatalf("unexpected identity mutation %s", r.URL.Path)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})}}
		got, err := registry.RegisterPhotos(t.Context(), operation, domain, state, func(Clients) error { return nil })
		if (err != nil) != test.wantError || (!test.wantError && got.PhotosSecret != savedSecret) {
			t.Fatalf("registered client reconciliation returned %+v, %v", got, err)
		}
	}
}

func TestControllerOriginIsExactIPv4LoopbackWithExplicitPort(t *testing.T) {
	for _, address := range []string{"http://127.0.0.1:18794", "http://127.0.0.1:18796"} {
		if !validControllerOrigin(address) {
			t.Errorf("rejected local controller origin %q", address)
		}
	}
	for _, address := range []string{"https://127.0.0.1:18796", "http://localhost:18796", "http://127.0.0.1:0", "http://127.0.0.1", "http://127.0.0.1:18796/", "http://127.0.0.1:18796?next=https://other.example", "http://127.0.0.1@other.example:18796", "http://10.0.0.2:18796"} {
		if validControllerOrigin(address) {
			t.Errorf("accepted origin outside the approved local scope: %q", address)
		}
	}
}

func TestRegistryRetriesOnlyOwnerSearch(t *testing.T) {
	for _, path := range []string{"/users/_search", "/projects", "/projects/1/apps/oidc"} {
		t.Run(path, func(t *testing.T) {
			calls := 0
			c := &http.Client{Transport: registryTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				b, err := io.ReadAll(r.Body)
				r.Body.Close()
				if err != nil || string(b) != `{"query":"fixture"}` {
					t.Fatal("lost request body")
				}
				status := 503
				if calls == 2 {
					status = 200
				}
				return &http.Response{StatusCode: status, Body: http.NoBody}, nil
			})}
			reg := Registry{Client: c, Issuer: "https://auth.example.test"}
			err := reg.call(t.Context(), http.MethodPost, path, map[string]string{"query": "fixture"}, nil)
			if path == "/users/_search" {
				if calls != 2 || err != nil {
					t.Fatalf("search: %d calls, %v", calls, err)
				}
			} else if calls != 1 || err == nil {
				t.Fatalf("registration: %d calls, %v", calls, err)
			}
		})
	}
}
