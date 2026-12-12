package resident

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"oikela/internal/proxmox"
)

func (p *providerControl) managedPlacement(target proxmox.EnrollmentTarget) (proxmox.ManagedHostConnection, proxmox.ManagedSegment, error) {
	var connection proxmox.ManagedHostConnection
	var segment proxmox.ManagedSegment
	if err := readPrivateJSON(p.dir, managedHostConnectionFile, &connection); err != nil {
		return connection, segment, err
	}
	intent := connection.Intent
	if connection.Origin == "" || intent.Node != target.Node || intent.VMID != target.VMID {
		return connection, segment, fmt.Errorf("the selected host and VM must match the dedicated network enrollment")
	}
	segment, err := proxmox.PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil)
	return connection, segment, err
}

func (p *providerControl) managedJobConnection(plan proxmox.WorkloadPlan) (proxmox.ManagedHostConnection, error) {
	connection, segment, err := p.managedPlacement(p.credentials.Target)
	if err != nil {
		return connection, err
	}
	if plan.OperationID != connection.Intent.Operation || plan.Node != segment.Node ||
		plan.VMID != connection.Intent.VMID || plan.Zone != segment.Zone || plan.Bridge != segment.VNet ||
		plan.Address != netip.PrefixFrom(segment.Household, segment.Subnet.Bits()).String() || plan.Gateway != segment.Gateway.String() {
		return connection, fmt.Errorf("the dedicated network enrollment changed after review")
	}
	return connection, nil
}

func (p *providerControl) reconcileManagedTrial(ctx context.Context, cancel bool) error {
	job := p.state.Job
	if p.running || p.credentials == nil || job == nil || !job.ManagedTrial ||
		(job.Status != "awaiting-household" && job.Status != "interrupted") {
		return fmt.Errorf("there is no active dedicated network trial to check")
	}
	connection, err := p.managedJobConnection(job.Review.Plan)
	if err != nil {
		return err
	}
	action := "status"
	if cancel {
		action = "cancel"
	}
	result, err := connection.Request(ctx, action)
	if err != nil {
		return err
	}
	if result.Phase == "kept" {
		var challenge managedAccessChallenge
		if err := readPrivateJSON(p.dir, managedAccessFile, &challenge); err != nil ||
			!challenge.Approved || !equal(challenge.Operation, job.Review.Plan.OperationID) {
			return fmt.Errorf("the host kept this segment without a matching recorded household access check")
		}
		if err := p.finishManagedTrial(result); err != nil {
			return err
		}
		_ = os.Remove(filepath.Join(p.dir, managedAccessFile))
		return nil
	}
	if result.Phase == "rolled-back" {
		job.Status = "rolled-back"
		job.Detail = "The host confirmed removal of the trial network and any attached trial VM."
	}
	job.Updated = time.Now().UTC()
	return p.save()
}
