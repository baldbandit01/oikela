package resident

import (
	"net/http"
	"strings"
)

func (a *identityAccess) origin(host string) string {
	if a.researchOrigin != "" {
		return a.researchOrigin
	}
	return controllerOrigin(host)
}

func (a *identityAccess) cookieName(name string) string {
	if a.researchOrigin != "" {
		return "__Host-" + name
	}
	return name
}

func (a *identityAccess) setCookie(w http.ResponseWriter, name, value, path string, maxAge int) {
	secure := a.researchOrigin != ""
	if secure {
		path = "/"
	}
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(name), Value: value, Path: path,
		Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

// The caller supplies this endpoint from saved server configuration, never
// from forwarding headers or a browser-supplied URL.
func controllerOrigin(host string) string {
	if strings.HasPrefix(host, "https://") {
		return host
	}
	return "http://" + host
}
func controllerHost(host string) string { return strings.TrimPrefix(host, "https://") }
