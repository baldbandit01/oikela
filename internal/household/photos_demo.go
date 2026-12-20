//go:build oikela_photos_demo

package household

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"golang.org/x/oauth2"
	"io"
	"net/http"
)

func controllerPhotosURL(string) string { return "/home/photos/open" }

// The application, not Oikela, exchanges this second authorization code.
// The controller's own code flow still requires its signed nonce.
func (l *SetupLogin) OpenDemoPhotos(ctx context.Context, cl *http.Client, domain, clientID string) (string, error) {
	return l.openLibrary(ctx, cl, domain, clientID, "owner@"+domain, true)
}

// OpenInvitedLibrary only accepts a non-admin account created by the lab workflow.
func (l *SetupLogin) OpenInvitedLibrary(ctx context.Context, cl *http.Client, domain, clientID, email string) (string, error) {
	if email == "owner@"+domain || email == "" {
		return "", ErrLogin
	}
	return l.openLibrary(ctx, cl, domain, clientID, email, false)
}
func (l *SetupLogin) openLibrary(ctx context.Context, cl *http.Client, domain, clientID, email string, admin bool) (string, error) {
	if l.issuer != "https://auth."+domain || clientID == "" {
		return "", ErrLogin
	}
	base := "https://photos." + domain
	callback := base + "/auth/login"
	post := func(path string, body any, out any) error {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, "POST", base+"/api/oauth/"+path, bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", base)
		res, err := cl.Do(req)
		if err != nil {
			return errors.New("Photos is unavailable")
		}
		defer res.Body.Close()
		if (res.StatusCode != 200 && res.StatusCode != 201) || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(out) != nil {
			return errors.New("Photos could not complete " + path)
		}
		return nil
	}
	state, verifier := oauth2.GenerateVerifier(), oauth2.GenerateVerifier()
	challenge := oauth2.S256ChallengeFromVerifier(verifier)
	var start struct{ URL string }
	if err := post("authorize", map[string]string{"redirectUri": callback, "state": state, "codeChallenge": challenge}, &start); err != nil {
		return "", err
	}
	cb, err := l.authorize(ctx, start.URL, clientID, callback, state, challenge)
	if err != nil {
		return "", err
	}
	var session struct {
		AccessToken, UserEmail string
		IsAdmin                bool
	}
	if err := post("callback", map[string]string{"url": cb.String(), "state": state, "codeVerifier": verifier}, &session); err != nil {
		return "", err
	}
	if session.IsAdmin != admin || session.UserEmail != email || len(session.AccessToken) < 20 || len(session.AccessToken) > 4096 {
		return "", ErrLogin
	}
	return session.AccessToken, nil
}
