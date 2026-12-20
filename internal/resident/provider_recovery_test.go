package resident

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"oikela/internal/proxmox"
)

func TestRecoveryUsesOnlyJournaledProviderScope(t *testing.T) {
	dir := t.TempDir()
	target := proxmox.EnrollmentTarget{Origin: "https://pve.example:8006", Node: "pve", VMID: 101,
		Zone: "srzone", Bridge: "srdev", DiskStorage: "disks", ImageStorage: "staging"}
	prefs, err := json.Marshal(proxmox.EnrollmentPreferences{EnrollmentTarget: target})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "storage-preferences.json"), prefs, 0600); err != nil {
		t.Fatal(err)
	}
	const id = "96f2af25cc54"
	audit, work := "oikela-audit-"+id+"@pve", "oikela-work-"+id+"@pve"
	p := &providerControl{dir: dir, state: providerState{EnrollmentPending: true, Enrollment: []string{
		"Approved Proxmox identity enrollment for pve", "Planned users " + audit + " and " + work,
	}}}
	for _, candidate := range []struct {
		kind, user string
		grants     []proxmox.Grant
	}{{"audit", audit, target.AuditGrants()}, {"work", work, target.ManagementGrants()}} {
		p.state.Enrollment = append(p.state.Enrollment, "created token "+candidate.user+"!controller")
		for index, grant := range candidate.grants {
			role := fmt.Sprintf("Oikela_%s_%s_%d", candidate.kind, id, index)
			p.state.Enrollment = append(p.state.Enrollment,
				"assigned "+role+" to "+candidate.user+" on "+grant.Path,
				"assigned "+role+" to "+candidate.user+"!controller on "+grant.Path)
		}
	}
	plan, err := p.recoveryPlan()
	if err != nil || plan.Target != target || plan.AuditTokenID != audit+"!controller-recovery" ||
		plan.WorkloadTokenID != work+"!controller-recovery" {
		t.Fatalf("unexpected recovered scope: %+v: %v", plan, err)
	}
	create, assign := plan.CreateCommands(), plan.AssignCommands()
	if !strings.Contains(create, "pveum user token add '"+audit+"' 'controller-recovery' --privsep 1") ||
		!strings.Contains(assign, "pveum acl modify '/vms' --tokens '"+audit+"!controller-recovery' --roles Oikela_audit_"+id+"_1 --propagate 1") ||
		!strings.Contains(assign, "pveum acl modify '/vms/101' --tokens '"+work+"!controller-recovery' --roles Oikela_work_"+id+"_0 --propagate 0") ||
		strings.Count(assign, "pveum acl modify") != 8 || strings.Contains(assign, "$") {
		t.Fatal("recovery instructions did not include the exact token and ACL commands")
	}
	if err := p.recoverEnrollment(context.Background(), url.Values{"recovery_scope": {plan.ReviewScope()}, "audit_id": {work + "!controller-recovery"}, "audit_value": {"sample-secret"}}); err == nil ||
		strings.Contains(err.Error(), "sample-secret") {
		t.Fatal("accepted another token ID or leaked its secret")
	}
	// Older controllers used preferences. Even a change to just the CA
	// after rendering must require fresh review before using either token.
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	changed, err := json.Marshal(proxmox.EnrollmentPreferences{EnrollmentTarget: target, ProviderCA: append([]byte("old notes\n"), cert...)})
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(dir, "storage-preferences.json"), changed); err != nil {
		t.Fatal(err)
	}
	updated, err := p.recoveryPlan()
	if err != nil || string(updated.providerCA) != string(cert) {
		t.Fatal("legacy recovery did not isolate the public certificate")
	}
	if err := p.recoverEnrollment(t.Context(), url.Values{"recovery_scope": {plan.ReviewScope()}}); err == nil || !strings.Contains(err.Error(), "Review the server") {
		t.Fatal("stale trust accepted")
	}
	index := len(p.state.Enrollment) - 2
	p.state.Enrollment[index] = strings.Replace(p.state.Enrollment[index], "/srdev", "/srprod", 1)
	if _, err := p.recoveryPlan(); err == nil {
		t.Fatal("accepted a mismatched user and token scope")
	}
}
