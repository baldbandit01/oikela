package household

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Registry struct {
	Client           *http.Client
	Issuer, Token    string
	ControllerOrigin string
}
type Clients struct {
	Project, Owner, SetupUser, ControllerID, PhotosID, PhotosSecret, PortalID, PortalSecret string
	ControllerSecret                                                                        string `json:",omitempty"`
}
type registryUser struct {
	ID, UserName, State string
	Human, Machine      json.RawMessage
}
type registryProject struct{ ID, Name, State string }
type registryApp struct {
	ID, Name, State string
	OIDCConfig      struct {
		ClientID, AuthMethodType, AppType string
		RedirectURIs                      []string
	}
}

var providerID = regexp.MustCompile(`^[0-9]{1,24}$`)

type registryHTTPError struct {
	path   string
	status int
}

func (e registryHTTPError) Error() string {
	return fmt.Sprintf("household identity operation %s returned HTTP %d", e.path, e.status)
}

// Discovery can respond before the restored user service is ready.
// Only retry explicitly read-only operations. Never replay a password,
// session, registration or authorization request.
func identityRequest(client *http.Client, req *http.Request, readOnly bool) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		res, err := client.Do(req)
		if err != nil || !readOnly || res.StatusCode != http.StatusServiceUnavailable || attempt == 4 || (req.Body != nil && req.GetBody == nil) {
			return res, err
		}
		res.Body.Close()
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After((250 * time.Millisecond) << attempt):
		}
		req = req.Clone(req.Context())
		if req.GetBody != nil {
			req.Body, err = req.GetBody()
			if err != nil {
				return nil, err
			}
		}
	}
}

func (r Registry) call(ctx context.Context, method, path string, input, output any) error {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.Issuer+"/management/v1"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.Token)
	req.Header.Set("Accept", "application/json")
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := identityRequest(r.Client, req, method == http.MethodPost && path == "/users/_search")
	if err != nil {
		return fmt.Errorf("the household identity management connection failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return registryHTTPError{path, response.StatusCode}
	}
	if output != nil && json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(output) != nil {
		return fmt.Errorf("the household identity provider returned an invalid response")
	}
	return nil
}

func (r Registry) users(ctx context.Context, username string) (owner, setup string, err error) {
	var response struct{ Result []registryUser }
	if err := r.call(ctx, http.MethodPost, "/users/_search", map[string]any{"query": map[string]any{"limit": 100}}, &response); err != nil {
		return "", "", err
	}
	if len(response.Result) >= 100 {
		return "", "", fmt.Errorf("cannot confirm the initial household identity scope")
	}
	for _, user := range response.Result {
		if !providerID.MatchString(user.ID) || user.State != "USER_STATE_ACTIVE" {
			continue
		}
		switch {
		case user.UserName == username && len(user.Human) > 0 && string(user.Human) != "null" && owner == "":
			owner = user.ID
		case user.UserName == "oikela-setup" && len(user.Machine) > 0 && string(user.Machine) != "null" && setup == "":
			setup = user.ID
		}
	}
	if owner == "" || setup == "" {
		return "", "", fmt.Errorf("the expected household owner and provisioning identities were not found")
	}
	return owner, setup, nil
}

func (r Registry) project(ctx context.Context, name, expected string) (string, error) {
	var response struct{ Result []registryProject }
	if err := r.call(ctx, http.MethodPost, "/projects/_search", map[string]any{"query": map[string]any{"limit": 100}}, &response); err != nil {
		return "", err
	}
	if len(response.Result) >= 100 {
		return "", fmt.Errorf("cannot confirm the household project scope")
	}
	for _, project := range response.Result {
		if project.Name != name {
			continue
		}
		if !providerID.MatchString(project.ID) || project.State != "PROJECT_STATE_ACTIVE" || (expected != "" && expected != project.ID) {
			return "", fmt.Errorf("the recorded household identity project differs")
		}
		return project.ID, nil
	}
	if expected != "" {
		return "", fmt.Errorf("the recorded household project is missing")
	}
	var created struct{ ID string }
	if err := r.call(ctx, http.MethodPost, "/projects", map[string]string{"name": name}, &created); err != nil {
		return "", err
	}
	if !providerID.MatchString(created.ID) {
		return "", fmt.Errorf("the household project creation could not be confirmed")
	}
	return created.ID, nil
}

func (r Registry) app(ctx context.Context, project, name, appType, method string, redirects []string, expectedID, expectedSecret string) (string, string, error) {
	path := "/projects/" + project + "/apps"
	var response struct{ Result []registryApp }
	if err := r.call(ctx, http.MethodPost, path+"/_search", map[string]any{"query": map[string]any{"limit": 100}}, &response); err != nil {
		return "", "", err
	}
	if len(response.Result) >= 100 {
		return "", "", fmt.Errorf("cannot confirm the household application scope")
	}
	for _, app := range response.Result {
		if app.Name != name {
			continue
		}
		actual := slices.Clone(app.OIDCConfig.RedirectURIs)
		slices.Sort(actual)
		want := slices.Clone(redirects)
		slices.Sort(want)
		actualType := app.OIDCConfig.AppType
		if actualType == "" {
			// Zitadel's REST gateway can omit the protobuf zero value.
			// WEB is the defined default for an existing OIDC config.
			actualType = "OIDC_APP_TYPE_WEB"
		}
		if !providerID.MatchString(app.ID) || app.State != "APP_STATE_ACTIVE" || app.OIDCConfig.ClientID == "" || actualType != appType || app.OIDCConfig.AuthMethodType != method || !slices.Equal(actual, want) || (expectedID != "" && expectedID != app.OIDCConfig.ClientID) {
			return "", "", fmt.Errorf("the existing household application settings differ from the reviewed client")
		}
		if method == "OIDC_AUTH_METHOD_TYPE_NONE" || expectedSecret != "" {
			return app.OIDCConfig.ClientID, expectedSecret, nil
		}
		// A previous create may have completed before its one-time secret was saved.
		// Only the matching operation-owned client is rotated, before it is exposed.
		var renewed struct{ ClientSecret string }
		if err := r.call(ctx, http.MethodPost, path+"/"+app.ID+"/oidc_config/_generate_client_secret", map[string]any{}, &renewed); err != nil {
			return "", "", err
		}
		if renewed.ClientSecret == "" {
			return "", "", fmt.Errorf("the Photos client secret could not be recovered")
		}
		return app.OIDCConfig.ClientID, renewed.ClientSecret, nil
	}
	if expectedID != "" {
		return "", "", fmt.Errorf("the recorded household application is missing")
	}
	body := map[string]any{"name": name, "redirectUris": redirects, "responseTypes": []string{"OIDC_RESPONSE_TYPE_CODE"}, "grantTypes": []string{"OIDC_GRANT_TYPE_AUTHORIZATION_CODE"}, "appType": appType, "authMethodType": method, "version": "OIDC_VERSION_1_0", "devMode": appType == "OIDC_APP_TYPE_NATIVE", "idTokenUserinfoAssertion": true}
	var created struct{ AppID, ClientID, ClientSecret string }
	if err := r.call(ctx, http.MethodPost, path+"/oidc", body, &created); err != nil {
		return "", "", err
	}
	if !providerID.MatchString(created.AppID) || created.ClientID == "" || (method != "OIDC_AUTH_METHOD_TYPE_NONE" && created.ClientSecret == "") {
		return "", "", fmt.Errorf("the household application registration could not be confirmed")
	}
	return created.ClientID, created.ClientSecret, nil
}

// Register binds the two OIDC clients to the exact recorded household project.
// save is called after each confirmed mutation, before proceeding to the next.
func (r Registry) Register(ctx context.Context, operation, username, domain, callback string, state Clients, coreOnly bool, save func(Clients) error) (Clients, error) {
	origin, hasCallback := strings.CutSuffix(callback, "/auth/callback")
	if !operationID.MatchString(operation) || username != "owner@"+domain || r.Issuer != "https://auth."+domain || !hasCallback || (!validControllerOrigin(origin) && !researchRegistryOrigin(r, domain, origin)) || strings.TrimSpace(r.Token) == "" {
		return state, fmt.Errorf("invalid household identity registration scope")
	}
	owner, setup, err := r.users(ctx, username)
	if err != nil {
		return state, err
	}
	if state.Owner != "" && state.Owner != owner || state.SetupUser != "" && state.SetupUser != setup {
		return state, fmt.Errorf("the recorded household identity changed")
	}
	state.Owner, state.SetupUser = owner, setup
	if err := save(state); err != nil {
		return state, err
	}
	state.Project, err = r.project(ctx, "Oikela household "+operation[:8], state.Project)
	if err != nil {
		return state, err
	}
	if err := save(state); err != nil {
		return state, err
	}
	// The provider stores projects asynchronously; give the read model time to see
	// the operation-owned project before its initial client registrations.
	select {
	case <-ctx.Done():
		return state, ctx.Err()
	case <-time.After(time.Second):
	}
	appType, method := "OIDC_APP_TYPE_NATIVE", "OIDC_AUTH_METHOD_TYPE_NONE"
	if researchRegistryOrigin(r, domain, origin) {
		appType, method = "OIDC_APP_TYPE_WEB", "OIDC_AUTH_METHOD_TYPE_POST"
	}
	state.ControllerID, state.ControllerSecret, err = r.app(ctx, state.Project, "Oikela Controller", appType, method, []string{callback}, state.ControllerID, state.ControllerSecret)
	if err != nil {
		return state, err
	}
	if err := save(state); err != nil {
		return state, err
	}
	if !coreOnly {
		state, err = r.registerPhotos(ctx, domain, state, save)
		if err != nil {
			return state, err
		}
	}
	state.PortalID, state.PortalSecret, err = r.app(ctx, state.Project, "Oikela Home", "OIDC_APP_TYPE_WEB", "OIDC_AUTH_METHOD_TYPE_POST", []string{"https://" + domain + "/auth/callback"}, state.PortalID, state.PortalSecret)
	if err != nil {
		return state, err
	}
	if err := save(state); err != nil {
		return state, err
	}
	return state, nil
}

func validControllerOrigin(origin string) bool {
	address, err := netip.ParseAddrPort(strings.TrimPrefix(origin, "http://"))
	return err == nil && address.Addr() == netip.AddrFrom4([4]byte{127, 0, 0, 1}) &&
		address.Port() != 0 && origin == "http://"+address.String()
}

// RegisterPhotos binds the optional app to an already recorded project.
// The caller must supply a separately authorized, short-lived management
// credential. No setup credential is retained or recreated by this method.
func (r Registry) RegisterPhotos(ctx context.Context, operation, domain string, state Clients, save func(Clients) error) (Clients, error) {
	if !operationID.MatchString(operation) || !domainName.MatchString(domain) ||
		r.Issuer != "https://auth."+domain || strings.TrimSpace(r.Token) == "" ||
		!providerID.MatchString(state.Project) || !providerID.MatchString(state.Owner) ||
		state.ControllerID == "" || state.PortalID == "" {
		return state, fmt.Errorf("invalid recorded optional application registration scope")
	}
	// Recheck the operation-owned project before requesting any mutation.
	if _, err := r.project(ctx, "Oikela household "+operation[:8], state.Project); err != nil {
		return state, err
	}
	return r.registerPhotos(ctx, domain, state, save)
}

func (r Registry) registerPhotos(ctx context.Context, domain string, state Clients, save func(Clients) error) (Clients, error) {
	base := "https://photos." + domain
	var err error
	state.PhotosID, state.PhotosSecret, err = r.app(ctx, state.Project, "Oikela Photos", "OIDC_APP_TYPE_WEB", "OIDC_AUTH_METHOD_TYPE_POST", []string{base + "/auth/login", base + "/user-settings"}, state.PhotosID, state.PhotosSecret)
	if err != nil {
		return state, err
	}
	return state, save(state)
}

// RetireSetup removes the one operation-owned provisioning identity and
// confirms its token no longer authorizes this instance. Expired credentials
// also fail closed and require the owner's independent management access.
func (r Registry) RetireSetup(ctx context.Context, username string, clients Clients, coreOnly bool) error {
	if !providerID.MatchString(clients.SetupUser) || !providerID.MatchString(clients.Owner) || clients.SetupUser == clients.Owner || clients.ControllerID == "" || (coreOnly && clients.PortalID == "") || (!coreOnly && clients.PhotosID == "") {
		return fmt.Errorf("the temporary setup identity could not be determined safely")
	}
	owner, setup, err := r.users(ctx, username)
	var status registryHTTPError
	if errors.As(err, &status) && status.status == http.StatusUnauthorized {
		return nil
	}
	if err != nil {
		return err
	}
	if owner != clients.Owner || setup != clients.SetupUser {
		return fmt.Errorf("the identity provider returned a different setup account")
	}
	if err := r.call(ctx, http.MethodDelete, "/users/"+setup, nil, nil); err != nil {
		return err
	}
	for attempt := 0; attempt < 10; attempt++ {
		_, _, err := r.users(ctx, username)
		if errors.As(err, &status) && status.status == http.StatusUnauthorized {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("the temporary identity credential was not confirmed retired")
}
