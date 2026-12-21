package resident

import (
	"net/http"
)

// Household access is a read-only landing page. Everyday credentials stay
// with the household identity provider; the controller only manages recovery.
func (p *providerControl) serveHouseholdAccess(w http.ResponseWriter, r *http.Request, csrf, method string, access *identityAccess) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	op := view.State.HomePreparation
	if op == nil || !op.complete() {
		http.Redirect(w, r, view.journeyPath(), http.StatusSeeOther)
		return
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		http.Error(w, "Household owner access requires recovery", http.StatusServiceUnavailable)
		return
	}
	if method == "local recovery" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = setupCheckpoint.ExecuteTemplate(w, "home-recovery-access", struct {
			Header homeHeader
			CSRF   string
		}{homeHeader{Name: "Recovery access", Status: "access"}, csrf})
		return
	}
	if method != "OIDC" {
		http.Redirect(w, r, "/auth/oidc?return_to=%2Fhome%2Faccess", http.StatusSeeOther)
		return
	}
	model := struct {
		Header  homeHeader
		HomeURL string
		CSRF    string
	}{homeHeader{Name: op.Plan.Home.Name, Status: "access"}, "https://" + op.Plan.Home.Domain, csrf}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = setupCheckpoint.ExecuteTemplate(w, "home-access", model)
}
