package resident

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"oikela/internal/proxmox"
)

var plannedProviderUsers = regexp.MustCompile(`^Planned users oikela-audit-([a-f0-9]{12})@pve and oikela-work-([a-f0-9]{12})@pve$`)

type enrollmentRecovery struct {
	Target                        proxmox.EnrollmentTarget
	AuditTokenID, WorkloadTokenID string
	providerCA                    []byte
	journalID                     string
}

// ReviewScope binds the displayed recovery form to the site, including
// the trust material read from preferences for pre-snapshot journals.
func (plan enrollmentRecovery) ReviewScope() string {
	data, _ := json.Marshal(proxmox.EnrollmentPreferences{EnrollmentTarget: plan.Target, ProviderCA: plan.providerCA})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// Reconstruct confirmed grants from the journal even with a saved site.
// Approval alone does not prove that either identity was created.
func (p *providerControl) recoveryPlan() (*enrollmentRecovery, error) {
	if !p.state.EnrollmentPending || p.credentials != nil || len(p.state.Enrollment) < 2 {
		return nil, fmt.Errorf("there is no interrupted Proxmox enrollment to recover")
	}
	match := plannedProviderUsers.FindStringSubmatch(p.state.Enrollment[1])
	if len(match) != 3 || match[1] != match[2] {
		return nil, fmt.Errorf("the recorded Proxmox identities could not be confirmed")
	}
	var previous proxmox.EnrollmentPreferences
	if p.state.PendingSite != nil {
		previous = *p.state.PendingSite
	} else if err := readPrivateJSON(p.dir, "storage-preferences.json", &previous); err != nil || previous.Origin == "" {
		return nil, fmt.Errorf("the recorded Proxmox site address could not be confirmed")
	}
	publicCA, err := proxmox.PublicProviderCA(previous.ProviderCA)
	if err != nil {
		return nil, err
	}
	origin, err := proxmox.EnrollmentOrigin(previous.Origin)
	if err != nil || origin != previous.Origin {
		return nil, fmt.Errorf("the recorded Proxmox site address is invalid")
	}
	id := match[1]
	auditUser, workUser := "oikela-audit-"+id+"@pve", "oikela-work-"+id+"@pve"
	confirmed := make(map[string]bool)
	for _, item := range p.state.Enrollment {
		confirmed[item] = true
	}
	pathFor := func(kind, user string, index int) string {
		prefix := fmt.Sprintf("assigned Oikela_%s_%s_%d to %s!controller on ", kind, id, index, user)
		for _, entry := range p.state.Enrollment {
			if path, found := strings.CutPrefix(entry, prefix); found {
				return path
			}
		}
		return ""
	}
	node, hasNode := strings.CutPrefix(pathFor("audit", auditUser, 0), "/nodes/")
	disk, hasDisk := strings.CutPrefix(pathFor("audit", auditUser, 2), "/storage/")
	image, hasImage := strings.CutPrefix(pathFor("audit", auditUser, 3), "/storage/")
	vm, hasVM := strings.CutPrefix(pathFor("work", workUser, 0), "/vms/")
	vmid, err := strconv.Atoi(vm)
	network, hasNetwork := strings.CutPrefix(pathFor("work", workUser, 3), "/sdn/zones/")
	zone, bridge, hasBridge := strings.Cut(network, "/")
	target := proxmox.EnrollmentTarget{Origin: origin, Node: node, DiskStorage: disk, ImageStorage: image,
		VMID: vmid, Zone: zone, Bridge: bridge}
	if p.state.PendingSite != nil {
		target.ISOStorage = previous.ISOStorage
		if target != previous.EnrollmentTarget {
			return nil, fmt.Errorf("the recorded permissions differ from the approved connection")
		}
	}
	if !hasNode || !hasDisk || !hasImage || !hasVM || !hasNetwork || !hasBridge || err != nil || target.Validate() != nil ||
		!confirmed["Approved Proxmox identity enrollment for "+node] {
		return nil, fmt.Errorf("the reviewed Proxmox scope could not be recovered from the journal")
	}
	for _, identity := range []struct {
		kind, user string
		grants     []proxmox.Grant
	}{{"audit", auditUser, target.AuditGrants()}, {"work", workUser, target.ManagementGrants()}} {
		if !confirmed["created token "+identity.user+"!controller"] {
			return nil, fmt.Errorf("the journal does not confirm both original tokens")
		}
		for index, grant := range identity.grants {
			role := fmt.Sprintf("Oikela_%s_%s_%d", identity.kind, id, index)
			if !confirmed["assigned "+role+" to "+identity.user+" on "+grant.Path] ||
				!confirmed["assigned "+role+" to "+identity.user+"!controller on "+grant.Path] {
				return nil, fmt.Errorf("the journal does not confirm the complete reviewed ACLs")
			}
		}
	}
	return &enrollmentRecovery{Target: target, AuditTokenID: auditUser + "!controller-recovery",
		WorkloadTokenID: workUser + "!controller-recovery", providerCA: publicCA, journalID: id}, nil
}

// Commands contain the confirmed paths and identifiers only, never token values.
func (plan enrollmentRecovery) CreateCommands() string {
	var lines []string
	for _, id := range []string{plan.AuditTokenID, plan.WorkloadTokenID} {
		user, token, _ := strings.Cut(id, "!")
		lines = append(lines, fmt.Sprintf("pveum user token add '%s' '%s' --privsep 1 --output-format json-pretty", user, token))
	}
	return strings.Join(lines, "\n")
}

func (plan enrollmentRecovery) AssignCommands() string {
	lines := []string{"(", "  set -e"}
	for _, entry := range []struct {
		kind, tokenID string
		grants        []proxmox.Grant
	}{{"audit", plan.AuditTokenID, plan.Target.AuditGrants()}, {"work", plan.WorkloadTokenID, plan.Target.ManagementGrants()}} {
		for index, grant := range entry.grants {
			propagate := 0
			if grant.Path == "/vms" {
				propagate = 1
			}
			lines = append(lines, fmt.Sprintf("  pveum acl modify '%s' --tokens '%s' --roles Oikela_%s_%s_%d --propagate %d",
				grant.Path, entry.tokenID, entry.kind, plan.journalID, index, propagate))
		}
	}
	return strings.Join(append(lines, ")"), "\n")
}

func (p *providerControl) recoverEnrollment(ctx context.Context, form url.Values) error {
	plan, err := p.recoveryPlan()
	if err != nil {
		return err
	}
	if !equal(plan.ReviewScope(), form.Get("recovery_scope")) {
		return fmt.Errorf("The connection details changed. Review the server again before entering replacement credentials.")
	}
	auditID, workloadID := strings.TrimSpace(form.Get("audit_id")), strings.TrimSpace(form.Get("workload_id"))
	if auditID != plan.AuditTokenID || workloadID != plan.WorkloadTokenID {
		return fmt.Errorf("use the replacement token IDs shown for the two recorded Proxmox users")
	}
	auditValue, workloadValue := strings.TrimSpace(form.Get("audit_value")), strings.TrimSpace(form.Get("workload_value"))
	if auditValue == "" || workloadValue == "" {
		return fmt.Errorf("enter both replacement token values")
	}
	audit, workload := auditID+"="+auditValue, workloadID+"="+workloadValue
	credentials := &providerCredentials{Target: plan.Target, Audit: audit, Workload: workload, ProviderCA: plan.providerCA}
	if err := credentials.generateGuestKey(ctx, p.dir); err != nil {
		return err
	}
	return p.completeEnrollment(ctx, credentials)
}
