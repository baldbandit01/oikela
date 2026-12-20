package household

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
)

// SetupLogin is a short-lived Login V2 client for the recorded first owner.
// Never serialize it, pass its credentials to a browser, or follow arbitrary redirects.
type SetupLogin struct {
	client        *http.Client
	issuer, token string
	id, session   string
}

var ErrLogin = errors.New("Your home could not confirm sign-in. Your setup is saved. Try again with the password you chose.")
var ErrPolicy = errors.New("Your sign-in service needs another way to verify you. Setup has paused without changing your sign-in settings.")

func NewSetupLogin(client *http.Client, domain, token string) *SetupLogin {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &SetupLogin{client: &c, issuer: "https://auth." + domain, token: token}
}

func (l *SetupLogin) api(ctx context.Context, method, path string, data, out any) error {
	var body io.Reader
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return ErrLogin
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, l.issuer+path, body)
	if err != nil {
		return ErrLogin
	}
	req.Header.Set("Authorization", "Bearer "+l.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := identityRequest(l.client, req, method == http.MethodGet)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrLogin
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 201 {
		return ErrLogin
	}
	if out != nil && json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out) != nil {
		return ErrLogin
	}
	return nil
}

// A retry after a lost password-change response must authenticate with the
// chosen password. Never replace a password that is already permanent.
func (l *SetupLogin) Authenticate(ctx context.Context, owner, activation, password string) error {
	l.id, l.session = "", ""
	if !providerID.MatchString(owner) || l.token == "" || password == "" || password == activation {
		return ErrLogin
	}
	var user struct {
		User struct {
			UserID, State string
			Human         *struct {
				PasswordChangeRequired bool
				Email                  struct{ IsVerified bool }
			}
		}
	}
	path := "/v2/users/" + owner
	if err := l.api(ctx, "GET", path, nil, &user); err != nil {
		return err
	}
	u := user.User
	if u.UserID != owner || u.Human == nil || u.State != "USER_STATE_ACTIVE" || !u.Human.Email.IsVerified {
		return ErrPolicy
	}
	var policy struct {
		Settings struct{ AllowUsernamePassword, AllowLocalAuthentication, ForceMFA, ForceMFALocalOnly bool }
	}
	if err := l.api(ctx, "GET", "/v2/settings/login", nil, &policy); err != nil {
		return err
	}
	s := policy.Settings
	var methods struct{ AuthMethodTypes []string }
	if err := l.api(ctx, "GET", path+"/authentication_methods", nil, &methods); err != nil {
		return err
	}
	if !s.AllowUsernamePassword || !s.AllowLocalAuthentication || s.ForceMFA || s.ForceMFALocalOnly || len(methods.AuthMethodTypes) != 1 || methods.AuthMethodTypes[0] != "AUTHENTICATION_METHOD_TYPE_PASSWORD" {
		return ErrPolicy
	}
	if u.Human.PasswordChangeRequired {
		if !activationPassword.MatchString(activation) {
			return ErrPolicy
		}
		change := map[string]any{"currentPassword": activation, "newPassword": map[string]any{"password": password, "changeRequired": false}}
		if err := l.api(ctx, "POST", path+"/password", change, nil); err != nil {
			return err
		}
	}
	var session struct{ SessionID, SessionToken string }
	checks := map[string]any{"user": map[string]string{"userId": owner}, "password": map[string]string{"password": password}}
	if err := l.api(ctx, "POST", "/v2/sessions", map[string]any{"checks": checks, "lifetime": "300s"}, &session); err != nil {
		return err
	}
	if session.SessionID == "" || session.SessionToken == "" {
		return ErrLogin
	}
	l.id, l.session = session.SessionID, session.SessionToken
	return nil
}

func redirect(ctx context.Context, c *http.Client, address string) (*url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, ErrLogin
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, ErrLogin
	}
	defer res.Body.Close()
	loc, err := res.Location()
	if err != nil || (res.StatusCode != 302 && res.StatusCode != 303 && res.StatusCode != 307) || loc.User != nil || loc.Fragment != "" {
		return nil, ErrLogin
	}
	return loc, nil
}

var loginRequestID = regexp.MustCompile(`^V2_[0-9]{1,24}$`)

// Authorize completes only a locally initiated code flow. Neither the
// password nor service authorization travels on any redirect.
func (l *SetupLogin) Authorize(ctx context.Context, address, clientID, callback string) (*url.URL, error) {
	return l.authorize(ctx, address, clientID, callback, "", "")
}

func (l *SetupLogin) authorize(ctx context.Context, address, clientID, callback, state, challenge string) (*url.URL, error) {
	auth, err := url.Parse(address)
	if err != nil || !sameIssuerEndpoint(l.issuer, address) || auth.Path != "/oauth/v2/authorize" || l.id == "" || clientID == "" {
		return nil, ErrLogin
	}
	q := auth.Query()
	if q.Get("client_id") != clientID || q.Get("redirect_uri") != callback || q.Get("response_type") != "code" || q.Get("state") == "" || (state == "" && q.Get("nonce") == "") || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		return nil, ErrLogin
	}
	if state != "" {
		// The Photos client owns its code exchange. Require the exact locally generated
		// state and PKCE challenge and only its registered login callback.
		if challenge == "" || q.Get("state") != state || q.Get("code_challenge") != challenge || q.Get("scope") != "openid email profile" || len(q) != 7 || auth.Fragment != "" {
			return nil, ErrLogin
		}
		for _, values := range q {
			if len(values) != 1 {
				return nil, ErrLogin
			}
		}
	}
	loc, err := redirect(ctx, l.client, address)
	if err != nil || !sameIssuerEndpoint(l.issuer, loc.String()) || loc.Path != "/ui/v2/login/login" {
		return nil, ErrLogin
	}
	id := loc.Query().Get("authRequest")
	if !loginRequestID.MatchString(id) {
		return nil, ErrLogin
	}
	var result struct{ CallbackURL string }
	login := map[string]any{"session": map[string]string{"sessionId": l.id, "sessionToken": l.session}}
	if err := l.api(ctx, "POST", "/v2/oidc/auth_requests/"+url.PathEscape(id), login, &result); err != nil {
		return nil, err
	}
	next, err := url.Parse(result.CallbackURL)
	if err != nil || next.User != nil || next.Fragment != "" {
		return nil, ErrLogin
	}
	if sameIssuerEndpoint(l.issuer, next.String()) && next.Path == "/oauth/v2/authorize/callback" {
		next, err = redirect(ctx, l.client, next.String())
		if err != nil {
			return nil, err
		}
	}
	if len(next.Query()["state"]) != 1 || len(next.Query()["code"]) != 1 || next.Scheme+"://"+next.Host+next.EscapedPath() != callback || next.Query().Get("state") != q.Get("state") || next.Query().Get("code") == "" || next.Query().Has("error") {
		return nil, ErrLogin
	}
	return next, nil
}

// Exercise the real portal callback in a separate short-lived client.
// This is a service check, not evidence that a second device can reach it.
func (l *SetupLogin) CheckPortal(ctx context.Context, portal *http.Client, domain, clientID string) error {
	origin := "https://" + domain
	c := *portal
	c.Jar, _ = cookiejar.New(nil)
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	auth, err := redirect(ctx, &c, origin+"/sign-in")
	if err != nil {
		return err
	}
	cb, err := l.Authorize(ctx, auth.String(), clientID, origin+"/auth/callback")
	if err != nil {
		return err
	}
	destination, err := redirect(ctx, &c, cb.String())
	if err != nil || destination.String() != origin+"/" {
		return ErrLogin
	}
	defer func() {
		req, _ := http.NewRequestWithContext(ctx, "POST", origin+"/sign-out", nil)
		req.Header.Set("Origin", origin)
		if res, e := c.Do(req); e == nil {
			res.Body.Close()
		}
	}()
	home, err := redirect(ctx, &c, origin+"/sign-in")
	if err != nil || home.String() != origin+"/" {
		return ErrLogin
	}
	return nil
}
