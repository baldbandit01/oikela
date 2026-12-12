package resident

import (
	"context"
	"encoding/json"
	"net/netip"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/proxmox"
)

func TestManagedTrialRemovalRequiresExactReviewedAuthorization(t *testing.T) {
	dir := t.TempDir()
	intent := proxmox.ManagedHostIntent{Node: "lab", Operation: "abcdef0123456789abcdef01", Allocation: netip.MustParsePrefix("172.30.249.0/28"), VMID: 106}
	plan, err := proxmox.PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(proxmox.ManagedHostConnection{Origin: "https://127.0.0.1:4444", Intent: intent})
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(dir, managedHostConnectionFile), data); err != nil {
		t.Fatal(err)
	}
	p := providerControl{dir: dir, draft: &providerDraft{ID: "current", ManagedPreview: &plan, ManagedOperation: intent.Operation}}
	p.draft.Target.Node = intent.Node
	for _, form := range []url.Values{
		{"draft": {"other"}, "operation": {intent.Operation}},
		{"draft": {"current"}, "operation": {"stale"}},
	} {
		if err := p.cancelManagedNetwork(context.Background(), form); err == nil || !strings.Contains(err.Error(), "review") {
			t.Fatalf("expected refusal before connecting to the host, got %v", err)
		}
	}
}

func TestManagedTrialCannotUseDifferentVMOrAddress(t *testing.T) {
	dir := t.TempDir()
	intent := proxmox.ManagedHostIntent{Node: "lab", Operation: "abcdef0123456789abcdef01", Allocation: netip.MustParsePrefix("172.30.249.0/28"), VMID: 106}
	segment, err := proxmox.PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	connection := proxmox.ManagedHostConnection{Origin: "https://127.0.0.1:4444", Intent: intent}
	data, err := json.Marshal(connection)
	if err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(dir, managedHostConnectionFile), data); err != nil {
		t.Fatal(err)
	}
	target := proxmox.EnrollmentTarget{Node: intent.Node, VMID: intent.VMID, Bridge: segment.VNet, Zone: segment.Zone}
	p := providerControl{dir: dir, credentials: &providerCredentials{Target: target}}
	plan := proxmox.WorkloadPlan{Node: intent.Node, VMID: intent.VMID, OperationID: intent.Operation,
		Bridge: segment.VNet, Zone: segment.Zone, Address: netip.PrefixFrom(segment.Household, segment.Subnet.Bits()).String(),
		Gateway: segment.Gateway.String()}
	if _, err := p.managedJobConnection(plan); err != nil {
		t.Fatal(err)
	}
	plan.VMID++
	if _, err := p.managedJobConnection(plan); err == nil {
		t.Fatal("accepted another workload")
	}
	plan.VMID--
	plan.Address = "172.30.249.12/28"
	if _, err := p.managedJobConnection(plan); err == nil {
		t.Fatal("accepted another address")
	}
}

func TestManagedKeepRejectsMissingIncorrectAndExpiredDeviceCodes(t *testing.T) {
	dir := t.TempDir()
	intent := proxmox.ManagedHostIntent{Node: "lab", Operation: strings.Repeat("a", 24), Allocation: netip.MustParsePrefix("172.30.249.0/28"), VMID: 106}
	segment, err := proxmox.PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, value any) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWrite(filepath.Join(dir, name), data); err != nil {
			t.Fatal(err)
		}
	}
	write(managedHostConnectionFile, proxmox.ManagedHostConnection{Origin: "https://127.0.0.1:4444", Intent: intent})
	plan := proxmox.WorkloadPlan{Node: intent.Node, VMID: intent.VMID, OperationID: intent.Operation,
		Bridge: segment.VNet, Zone: segment.Zone, Address: netip.PrefixFrom(segment.Household, segment.Subnet.Bits()).String(),
		Gateway: segment.Gateway.String()}
	p := providerControl{dir: dir, credentials: &providerCredentials{Target: proxmox.EnrollmentTarget{Node: intent.Node, VMID: intent.VMID}}}
	p.state.Job = &providerJob{ManagedTrial: true, Status: "awaiting-household", Review: proxmox.WorkloadReview{Plan: plan}}
	checkDenied := func(code string) {
		t.Helper()
		if err := p.keepManagedTrial(context.Background(), code); err == nil || !strings.Contains(err.Error(), "separate household device") {
			t.Fatalf("expected rejection before contacting the host, got %v", err)
		}
	}
	checkDenied("")
	challenge := managedAccessChallenge{Operation: intent.Operation, Code: "001122AABBCC", Deadline: time.Now().Add(time.Minute)}
	write(managedAccessFile, challenge)
	checkDenied("FFFFFFFFFFFF")
	challenge.Deadline = time.Now().Add(-time.Minute)
	write(managedAccessFile, challenge)
	checkDenied(challenge.Code)
}
