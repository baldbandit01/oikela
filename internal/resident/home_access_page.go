package resident

import "net/http"

// handleOwnerAccess handles Manage access and inline sign-in for the three
// core home destinations. Other sessions retain their existing route checks.
func (p *providerControl) handleOwnerAccess(w http.ResponseWriter, r *http.Request, host, csrf, method string, a *identityAccess, link identityLink) bool {
	path := r.URL.Path
	accessPage := path == "/home/access"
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
	if !a.isManagedOwner(link) || method != "" && method != "OIDC" {
		http.Error(w, "Sign in with your owner account to manage access.", http.StatusForbidden)
		return true
	}
	model := struct {
		Name, Owner, Destination, CSRF, Error string
		SignedIn                              bool
	}{Destination: path, CSRF: csrf}
	switch r.Method {
	case http.MethodGet:
		if method == "OIDC" {
			model.SignedIn = true
			model.Name, model.Owner = op.Plan.Home.Name, op.Plan.Home.Owner
		}
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) || r.PostForm.Get("action") != "signin" {
			http.Error(w, "Invalid owner sign-in request", http.StatusForbidden)
			return true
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
	_ = setupCheckpoint.ExecuteTemplate(w, "home-access", model)
	return true
}
