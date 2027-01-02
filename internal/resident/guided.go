package resident

import (
	_ "embed"
	"html/template"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
)

//go:embed guided.html
var guidedHTML string

type homeHeader struct{ Name, Status string }

var setupCheckpoint = template.Must(template.New("guided-setup").Parse(guidedHTML))

// retireCompletedSetup closes onboarding routes once HomePreparation is complete
// so stale bookmarks redirect home and replayed POST forms fail without effects.
func retireCompletedSetup(w http.ResponseWriter, r *http.Request, view providerView) bool {
	if view.State.HomePreparation == nil || !view.State.HomePreparation.complete() {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		http.Redirect(w, r, "/setup/welcome", http.StatusSeeOther)
	case http.MethodPost:
		http.Error(w, "Setup is complete. Manage your home from Welcome.", http.StatusConflict)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
	return true
}

func (p *providerControl) serveGuidedSetup(w http.ResponseWriter, r *http.Request, host, csrf string) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	if retireCompletedSetup(w, r, view) {
		return
	}
	if view.Target == nil {
		http.Redirect(w, r, view.SetupPath(), http.StatusSeeOther)
		return
	}
	var message string
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
			http.Error(w, "Invalid request", http.StatusForbidden)
			return
		}
		action := r.PostForm.Get("action")
		switch action {
		case "", "check-site":
			action = "check-site"
		case "review-environment", "review-managed-environment", "apply-environment", "discard-review", "retry-before-submission", "reconcile", "check-managed-trial", "remove-managed-trial", "keep-managed-trial":
		default:
			http.Error(w, "Invalid setup action", http.StatusBadRequest)
			return
		}
		r.PostForm.Set("action", action)
		if err := p.action(r.Context(), r.PostForm); err == nil {
			destination := "/setup"
			if action == "check-site" {
				destination += "#readiness-result"
			}
			http.Redirect(w, r, destination, http.StatusSeeOther)
			return
		} else if err == errGuestSelectionChanged || action == "keep-managed-trial" {
			message = err.Error()
		}
		view = p.view("", nil)
		if message == "" {
			message = "Oikela could not complete this setup action. Check the connection and try again."
		}
		if action == "check-site" && r.PostForm.Get("network_mode") == "adopt" {
			if _, err := adoptNetworkPlan(r.PostForm.Get("network_plan")); err != nil {
				message = err.Error()
			}
		}
		if action == "check-site" && !view.CanCheckSite {
			message = "Review the current environment verification before starting another network check."
		}
	}
	model := struct {
		Provider                  providerView
		Input                     readinessInput
		Result                    *siteReadiness
		GuestVerified             bool
		CSRF, Error, ImportedPlan string
	}{Provider: view, CSRF: csrf, Error: message}
	model.Input = readinessInput{Subnet: view.Network.CIDR, Gateway: view.Network.Gateway}
	if result := view.State.SiteReadiness; result.matches(*view.Target) {
		model.Result = result
		model.Input = result.Input
		if result.Input.Mode == "adopt" {
			address := result.Address
			if address == "" {
				if subnet, err := netip.ParsePrefix(result.Input.Subnet); err == nil {
					address = result.Input.Address + "/" + strconv.Itoa(subnet.Bits())
				}
			}
			model.ImportedPlan = strings.TrimSpace(address + " " + result.Input.Gateway + " " + result.Input.Exclusions)
		}
		model.GuestVerified = view.environmentVerified()
	}
	if message != "" && r.PostForm.Get("network_mode") == "adopt" {
		model.Input.Mode = "adopt"
		model.Input.Reserved = r.PostForm.Get("adopt_reserved") == "yes"
		model.ImportedPlan = r.PostForm.Get("network_plan")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if message != "" {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "connection-checkpoint", model)
}

func (v providerView) journeyPath() string {
	if v.State.HomePreparation != nil && v.State.HomePreparation.complete() {
		return "/setup/welcome"
	}
	if v.State.HomePreparation != nil {
		return "/setup/prepare"
	}
	if _, ready := v.preparationPlan(); ready {
		return "/setup/prepare"
	}
	if v.State.Home != nil && v.State.HomeDNS != nil && v.State.HomeDNS.Phase == "verified" {
		return "/setup/storage"
	}
	if v.State.Home != nil {
		return "/setup/home"
	}
	return "/setup"
}
