package resident

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"oikela/internal/proxmox"
)

func TestManagedTrialReviewDisclosureOnBothScreens(t *testing.T) {
	p := reviewedGuestFixture(t, "home-01")
	p.state.Job.ManagedTrial = true
	p.state.Job.SiteCheck = nil
	guided := httptest.NewRecorder()
	p.serveGuidedSetup(guided, httptest.NewRequest(http.MethodGet, "http://localhost/setup", nil), "localhost", "fixture")
	var technical bytes.Buffer
	model := struct {
		Provider providerView
		CSRF     string
		Nav      adminNav
		Guided   bool
	}{Provider: p.view("", nil), CSRF: "fixture", Nav: adminNav{"proxmox", "fixture", true}}
	if err := providerPage.Execute(&technical, model); err != nil {
		t.Fatal(err)
	}
	for name, page := range map[string]string{"guided": guided.Body.String(), "technical": technical.String()} {
		for _, want := range []string{"home-01", "dedicated network", "expires", "removes", "lose access", "data stored only there may be lost", "Setup files can remain"} {
			if !strings.Contains(page, want) {
				t.Errorf("%s review omitted %q", name, want)
			}
		}
	}
	for _, want := range []string{"Approve network trial and create VM"} {
		if !strings.Contains(technical.String(), want) {
			t.Errorf("technical trial review omitted %q", want)
		}
	}
	p.state.Job.ManagedTrial = false
	technical.Reset()
	model.Provider = p.view("", nil)
	if err := providerPage.Execute(&technical, model); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(technical.String(), "Approve and create VM") || strings.Contains(technical.String(), "Approve network trial and create VM") || strings.Contains(technical.String(), "If the trial expires") {
		t.Fatal("ordinary guest review gained managed-trial disclosure")
	}
}

func reviewedGuestFixture(t *testing.T, node string) *providerControl {
	t.Helper()
	plan := proxmox.WorkloadPlan{
		Origin: "https://cluster.example", Node: node, Kind: "qemu", ImageURL: "https://cdimage.debian.org/images/cloud/trixie/20261123-2671/debian-13-genericcloud-amd64-20261123-2671.qcow2",
		ImageChecksum: strings.Repeat("a", 128), ImageStorage: "staging", Address: "192.0.2.12/24", Gateway: "192.0.2.1", Operator: "oikela",
		PublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGwSK8Ep7hkVpuDYvfzw0D7p0YWVm+cEO35wC/kv1bBm",
		Boot:      true, VMID: 9913, Name: "oikela-validation-9913", Storage: "disks", Zone: "zone", Bridge: "testnet", OperationID: strings.Repeat("a", 24)}
	review, err := plan.Review()
	if err != nil {
		t.Fatal(err)
	}
	p, err := openProvider(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.cancel(); p.jobs.Wait() })
	target := proxmox.EnrollmentTarget{Origin: plan.Origin, Node: node, DiskStorage: plan.Storage, ImageStorage: plan.ImageStorage, VMID: plan.VMID, Bridge: plan.Bridge, Zone: plan.Zone}
	p.credentials = &providerCredentials{Target: target, GuestPublicKey: plan.PublicKey, RequireSiteReadiness: true}
	check := siteReadiness{Target: target, Ready: true, Address: plan.Address, Checked: time.Now().UTC(), Input: readinessInput{Gateway: plan.Gateway}, Firewall: "fixture"}
	current := check
	p.state.SiteReadiness = &current
	p.state.Job = &providerJob{Review: review, EnvironmentVerification: true, SiteCheck: &check, Status: "review"}
	return p
}

func TestReviewGuestTarget(t *testing.T) {
	first := reviewedGuestFixture(t, "home-01")
	second := reviewedGuestFixture(t, "home-10")
	render := func(p *providerControl, form url.Values) *httptest.ResponseRecorder {
		method := http.MethodGet
		if form != nil {
			method = http.MethodPost
			form.Set("csrf", "fixture")
		}
		r := httptest.NewRequest(method, "http://localhost/setup", strings.NewReader(form.Encode()))
		r.Header.Set("Origin", "http://localhost")
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		p.serveGuidedSetup(w, r, "localhost", "fixture")
		return w
	}
	for _, p := range []*providerControl{first, second} {
		page := render(p, nil)
		visible, _, _ := strings.Cut(page.Body.String(), "<details>")
		for _, want := range []string{p.credentials.Target.Node, "https://cluster.example", "oikela-validation-9913", "VM 9913", "testnet", "disks", "staging", "Cancel"} {
			if page.Code != 200 || !strings.Contains(visible, want) {
				t.Errorf("missing visible review detail %q", want)
			}
		}
	}
	stale := url.Values{"action": {"apply-environment"}, "digest": {first.state.Job.Review.Digest}}
	refused := render(second, stale)
	if refused.Code != http.StatusServiceUnavailable || !strings.Contains(refused.Body.String(), "Review your selection") || !strings.Contains(refused.Body.String(), "No new change was started") || second.state.Job.Status != "review" {
		t.Fatal("wrong guest approved")
	}
	cancel := url.Values{"action": {"discard-review"}, "digest": {second.state.Job.Review.Digest}}
	if render(second, cancel).Code != http.StatusSeeOther || second.state.Job != nil || second.running || first.state.Job.Status != "review" {
		t.Fatal("cancellation changed another selection")
	}
}

func TestChangedGuestTarget(t *testing.T) {
	for _, field := range []string{"server", "node", "storage", "image", "network", "id", "key", "review", "missing checks", "new checks", "duplicate approval"} {
		t.Run(field, func(t *testing.T) {
			p := reviewedGuestFixture(t, "home-01")
			form := url.Values{"action": {"apply-environment"}, "digest": {p.state.Job.Review.Digest}}
			switch field {
			case "server":
				p.credentials.Target.Origin = "https://another.example"
			case "node":
				p.credentials.Target.Node = "home-10"
			case "storage":
				p.credentials.Target.DiskStorage = "other"
			case "image":
				p.credentials.Target.ImageStorage = "other"
			case "network":
				p.credentials.Target.Bridge = "other"
			case "id":
				p.credentials.Target.VMID++
			case "key":
				p.credentials.GuestPublicKey = "changed"
			case "review":
				p.state.Job.Review.Plan.Name = "another"
			case "missing checks":
				p.state.Job.SiteCheck = nil
			case "new checks":
				p.state.SiteReadiness.Firewall = "other"
			case "duplicate approval":
				form.Add("digest", "other")
			}
			err := p.action(t.Context(), form)
			p.jobs.Wait()
			if err == nil || p.running || p.state.Job.Status != "review" {
				t.Fatal("changed selection reached execution")
			}
		})
	}
}

func TestGuestReviewRetryAndTrialForms(t *testing.T) {
	p := reviewedGuestFixture(t, "home-01")
	job := p.state.Job
	form := url.Values{"action": {"apply-environment"}, "digest": {job.Review.Digest}}
	// No tokens are installed. Only an exact approval should start the
	// worker. It must then stop during the read-only provider check.
	if err := p.action(t.Context(), form); err != nil {
		t.Fatal(err)
	}
	p.jobs.Wait()
	if !job.RetryBeforeSubmission() || job.Task != "" || p.running {
		t.Fatal("missing safe pre-submission interruption")
	}
	form.Set("action", "retry-before-submission")
	if err := p.action(t.Context(), form); err != nil || job.Status != "review" || p.running {
		t.Fatal("retry must return to review")
	}
	p.credentials.Target.Node = "home-10"
	form.Set("action", "apply-environment")
	if p.action(t.Context(), form) != errGuestSelectionChanged {
		t.Fatal("reconnected to a different target")
	}
	p.credentials.Target.Node = "home-01"
	job.Status, job.ManagedTrial, job.SiteCheck = "awaiting-household", true, nil
	page := httptest.NewRecorder()
	p.serveGuidedSetup(page, httptest.NewRequest("GET", "http://localhost/setup", nil), "localhost", "fixture")
	if strings.Count(page.Body.String(), `name="digest" value="`+job.Review.Digest+`"`) != 2 || !strings.Contains(page.Body.String(), "home-01") || !strings.Contains(page.Body.String(), "lose access") {
		t.Fatal("missing trial identity, impact or form binding")
	}
	other := reviewedGuestFixture(t, "home-10")
	for _, action := range []string{"keep-managed-trial", "check-managed-trial", "remove-managed-trial"} {
		for _, stale := range []string{"", other.state.Job.Review.Digest} {
			f := url.Values{"action": {action}, "digest": {stale}}
			if p.action(t.Context(), f) != errGuestSelectionChanged || job.Status != "awaiting-household" {
				t.Fatalf("accepted stale trial action %s", action)
			}
		}
	}
}
