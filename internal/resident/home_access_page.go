package resident

import "net/http"

// handleOwnerAccess handles Manage access and inline sign-in for a
// completed core home. Other sessions retain their existing route checks.
func (p *providerControl) handleOwnerAccess(w http.ResponseWriter, r *http.Request, host, csrf, method string, a *identityAccess, link identityLink) bool {
	path := r.URL.Path
	accessPage := path == "/home/access"
	sectionPage := path == "/auth/password" || path == "/auth/settings"
	expiredChange := path == "/auth/password" && r.Method == http.MethodPost
	if sectionPage && (method != "" || r.Method != http.MethodGet && !expiredChange) {
		return false
	}
	if !accessPage && method != "" && r.Method == http.MethodGet {
		return false
	}
	view := p.view("", nil)
	op := view.State.HomePreparation
	if op == nil || !op.Plan.CoreOnly || !op.complete() {
		if !accessPage {
			return false
		}
		http.NotFound(w, r)
		return true
	}
	managed := a.isManagedOwner(link)
	if sectionPage && !managed {
		return false
	}
	if !managed || method != "" && method != "OIDC" {
		http.Error(w, "Sign in with your owner account to manage access.", http.StatusForbidden)
		return true
	}
	model := struct {
		Name, Owner, Destination, CSRF, Error, Section string
		SignedIn                                       bool
	}{Destination: path, CSRF: csrf}
	code := http.StatusOK
	switch {
	case sectionPage:
		// Never treat an expired password-change POST as owner credentials.
		// Only a new sign-in form can request the section again.
		model.Destination = "/home/access"
		if path == "/auth/password" {
			model.Section = "password"
		} else {
			model.Section = "settings"
		}
		if expiredChange {
			code = http.StatusUnauthorized
			model.Error = "Your session ended. Your recovery password was not changed. Sign in to try again."
		}
	case r.Method == http.MethodGet:
		if method == "OIDC" {
			model.SignedIn = true
			model.Name, model.Owner = op.Plan.Home.Name, op.Plan.Home.Owner
		}
	case r.Method == http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) || r.PostForm.Get("action") != "signin" {
			http.Error(w, "Invalid owner sign-in request", http.StatusForbidden)
			return true
		}
		if accessPage {
			model.Section = r.PostForm.Get("section")
			switch model.Section {
			case "":
			case "password":
				path = "/auth/password"
			case "settings":
				path = "/auth/settings"
			default:
				http.Error(w, "Invalid access section", http.StatusForbidden)
				return true
			}
		}
		// No Photos review or installation authorization on this route.
		if method == "OIDC" || p.confirmHomeOwner(w, r, a, view, link, "") == nil {
			http.Redirect(w, r, path, http.StatusSeeOther)
			return true
		}
		model.Error = "We couldn’t sign you in. Check your owner password and make sure your home is online."
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return true
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_ = setupCheckpoint.ExecuteTemplate(w, "home-access", model)
	return true
}
