package photos

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestConfigureRecordedPhotosLogin(t *testing.T) {
	const password = "this fixture includes a \"quoted\" password"
	admin, err := json.Marshal(map[string]string{"name": "Household owner", "email": "owner@example.test", "password": password})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := Configure([]string{"login"}, bytes.NewReader(admin), &output); err != nil {
		t.Fatal(err)
	}
	var login map[string]string
	if err := json.Unmarshal(output.Bytes(), &login); err != nil || len(login) != 2 ||
		login["email"] != "owner@example.test" || login["password"] != password {
		t.Fatal("login does not preserve the recorded credentials")
	}
}

func TestConfigureRequiresProtectedPhotosFeatures(t *testing.T) {
	for _, response := range []string{`{"oauth":true}`, `{"oauth":true,"passwordLogin":true}`,
		`{"oauth":false,"passwordLogin":false}`, `{"oauth":"true","passwordLogin":false}`} {
		if err := Configure([]string{"features"}, strings.NewReader(response), &bytes.Buffer{}); err == nil {
			t.Fatalf("accepted %s", response)
		}
	}
	if err := Configure([]string{"features"}, strings.NewReader(`{"oauth":true,"passwordLogin":false}`), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}

func TestConfigurePhotosRoutesPreservesIdentity(t *testing.T) {
	const routes = "http:\n  routers:\n    identity-api:\n      service: identity\n  services:\n    identity:\n      loadBalancer: {}\n  middlewares:\n    login-root:\n      replacePath: {}\n"
	for _, mode := range []string{"true", "false"} {
		var output bytes.Buffer
		if err := Configure([]string{"routes", "home.example.test", mode}, strings.NewReader(routes), &output); err != nil {
			t.Fatal(err)
		}
		actual := output.String()
		for _, section := range []string{"identity-api:", "    identity:", "login-root:", "Host(`photos.home.example.test`)", "Host(`home.example.test`)"} {
			if !strings.Contains(actual, section) {
				t.Fatalf("the routes did not include %s", section)
			}
		}
		if strings.Contains(actual, "http://127.0.0.1:17882") != (mode == "true") ||
			strings.Contains(actual, "middlewares: [home-address]") != (mode == "false") {
			t.Fatal("the household home route does not match its setup mode")
		}
	}
	if err := Configure([]string{"routes", "home.example.test", "true"}, strings.NewReader(routes+"  routers:\n"), &bytes.Buffer{}); err == nil {
		t.Fatal("accepted ambiguous proxy configuration")
	}
}

func TestConfigurePhotosPreservesTheAlreadyRunningHomeProxyRoute(t *testing.T) {
	const existing = "http:\n  routers:\n    household-home:\n      rule: 'Host(`home.example.test`)'\n      service: home\n      tls: {}\n  services:\n    home:\n      loadBalancer:\n        servers: [{url: 'http://127.0.0.1:17882'}]\n"
	got, err := photoRoutes(existing, "home.example.test", true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(got, "    household-home:\n") != 1 || strings.Count(got, "    home:\n") != 1 || !strings.Contains(got, "    household-photos:\n") {
		t.Fatal("the optional app duplicated or lost an existing core route")
	}
	if _, err := photoRoutes(strings.Replace(existing, "17882", "17883", 1), "home.example.test", true); err == nil {
		t.Fatal("the optional app accepted an unexpected change to the core home service")
	}
}

func TestPhotosReviewMatchesPinnedRelease(t *testing.T) {
	const prefix = "image: ghcr.io/immich-app/immich-server:"
	if strings.Count(preparation, prefix) != 1 || !strings.Contains(preparation, prefix+Version+"@sha256:") {
		t.Fatal("Photos review and deployed image version differ")
	}
}
