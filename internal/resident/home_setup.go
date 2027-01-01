package resident

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

type homeIntent struct {
	Name, Owner, Domain, Access, PrimaryStorage string
	CertificateMode                             string `json:",omitempty"`
	AddressMode                                 string `json:",omitempty"`
}

func validHomeName(value string, maximum int) bool {
	if !utf8.ValidString(value) || value == "" || utf8.RuneCountInString(value) > maximum {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return false
		}
	}
	return true
}

// normalizeHomeDomain validates namespace intent. A separate provider operation
// must establish DNS authority and usable service access before setup completes.
func normalizeHomeDomain(input string) (string, bool) {
	domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(input), "."))
	if len(domain) > 253 || net.ParseIP(domain) != nil || !strings.Contains(domain, ".") {
		return domain, false
	}
	for _, label := range strings.Split(domain, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return domain, false
		}
		for _, ch := range label {
			if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') && ch != '-' {
				return domain, false
			}
		}
	}
	return domain, true
}

func (v providerView) environmentVerified() bool {
	return v.Target != nil && v.State.SiteReadiness.matches(*v.Target) && v.State.Job != nil &&
		v.State.Job.Status == "ready" && v.State.SiteReadiness.confirmsJob(v.State.Job.Review.Plan)
}

func (p *providerControl) saveHomeIntent(form url.Values) (homeIntent, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.state.HomePreparation != nil {
		return homeIntent{}, fmt.Errorf("the reviewed household preparation has already started")
	}
	home := homeIntent{Name: strings.TrimSpace(form.Get("home_name")), Owner: strings.TrimSpace(form.Get("owner_name")),
		Domain: strings.TrimSpace(form.Get("domain")), Access: form.Get("access")}
	if p.fatal != nil || (p.ctx != nil && p.ctx.Err() != nil) {
		return home, fmt.Errorf("Oikela needs to recover its setup state before changing home details")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return home, fmt.Errorf("wait for the controller update before changing home details")
	}
	if p.credentials == nil || !p.state.SiteReadiness.matches(p.credentials.Target) ||
		p.state.Job == nil || p.state.Job.Status != "ready" || !p.state.SiteReadiness.confirmsJob(p.state.Job.Review.Plan) {
		return home, fmt.Errorf("finish verifying your environment before saving these choices")
	}
	if !validHomeName(home.Name, 80) || !validHomeName(home.Owner, 100) {
		return home, fmt.Errorf("enter a home name and an owner name")
	}
	var assigned assignedHomeAddress
	if form.Get("address_mode") == "assigned" {
		var err error
		assigned, err = loadAssignedHomeAddress(p.dir)
		if err != nil || assigned.Domain == "" {
			return home, fmt.Errorf("the provider-assigned address is unavailable")
		}
		if assigned.Terms != "" && form.Get("assigned_terms_accepted") != "yes" &&
			(p.state.Home == nil || p.state.Home.AddressMode != "assigned" || p.state.Home.Domain != assigned.Domain) {
			return home, fmt.Errorf("review the certificate provider’s terms before using the assigned address")
		}
		home.Domain, home.AddressMode = assigned.Domain, "assigned"
	} else if form.Get("address_mode") != "" && form.Get("address_mode") != "existing" {
		return home, fmt.Errorf("choose an available household address")
	}
	domain, valid := normalizeHomeDomain(home.Domain)
	if !valid {
		return home, fmt.Errorf("enter a domain name, such as the domain you own or administer")
	}
	if home.Access != "private" {
		return home, fmt.Errorf("choose private access for this installation")
	}
	home.Domain = domain
	if p.state.HomeDNS != nil && p.state.HomeDNS.Domain != domain {
		return home, fmt.Errorf("reconcile or disconnect the recorded DNS provider before changing the domain")
	}
	previous := p.state.Home
	if previous != nil {
		home.PrimaryStorage = previous.PrimaryStorage
		home.CertificateMode = previous.CertificateMode
	}
	if assigned.Domain != "" {
		if err := persistAssignedACME(p.dir, assigned); err != nil {
			return home, err
		}
		home.CertificateMode = "acme"
	} else if previous != nil && previous.AddressMode == "assigned" {
		return home, fmt.Errorf("reconcile the assigned address before changing its source")
	}
	p.state.Home = &home
	if err := p.save(); err != nil {
		p.state.Home = previous
		return home, fmt.Errorf("Oikela could not save these choices. Try again.")
	}
	return home, nil
}

func (p *providerControl) serveHomeSetup(w http.ResponseWriter, r *http.Request, host, csrf string) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	if retireCompletedSetup(w, r, view) {
		return
	}
	if !view.environmentVerified() {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	model := struct {
		Header                                          homeHeader
		Home                                            homeIntent
		Target                                          string
		CSRF, Error                                     string
		Saved                                           bool
		DNS                                             *homeDNSOperation
		AssignedDomain, AssignedProvider, AssignedTerms string
	}{Target: view.Target.Node, CSRF: csrf}
	if view.State.Home != nil {
		model.Home, model.Saved = *view.State.Home, true
		model.Header.Name = model.Home.Name
	}
	model.DNS = view.State.HomeDNS
	if assigned, err := loadAssignedHomeAddress(p.dir); err == nil {
		model.AssignedDomain, model.AssignedProvider, model.AssignedTerms = assigned.Domain, assigned.Provider, assigned.Terms
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.Header.Get("Origin") != "http://"+host || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
			http.Error(w, "Invalid request", http.StatusForbidden)
			return
		}
		switch r.PostForm.Get("action") {
		case "verify-domain", "retry-domain":
			if err := p.verifyHomeDomain(r.Context(), r.PostForm); err != nil {
				model.Error = err.Error()
				model.DNS = p.view("", nil).State.HomeDNS
			}
		case "configure-certificate":
			if err := p.configureHomeACME(r.PostForm); err != nil {
				model.Error = err.Error()
			}
		case "", "save-home":
			home, err := p.saveHomeIntent(r.PostForm)
			if err != nil {
				model.Home, model.Saved, model.Error = home, false, err.Error()
			} else if home.AddressMode == "assigned" && (model.DNS == nil || model.DNS.Phase != "verified") {
				action := "verify-domain"
				if model.DNS != nil {
					action = "retry-domain"
				}
				if err := p.verifyHomeDomain(r.Context(), url.Values{"action": {action}}); err != nil {
					model.Home, model.Saved, model.Error = home, true, err.Error()
					model.DNS = p.view("", nil).State.HomeDNS
				}
			}
		default:
			http.Error(w, "Invalid home setup action", http.StatusBadRequest)
			return
		}
		if model.Error == "" {
			http.Redirect(w, r, "/setup/home", http.StatusSeeOther)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
	} else {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "home-setup", model)
}
