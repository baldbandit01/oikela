package resident

import "net/http"

func (a *identityAccess) origin(host string) string {
	if a.researchOrigin != "" {
		return a.researchOrigin
	}
	return "http://" + host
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
