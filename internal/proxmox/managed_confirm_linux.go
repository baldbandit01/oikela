//go:build linux

package proxmox

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

func confirmManagedHost(ctx context.Context, intent ManagedHostIntent) (ManagedHostResult, error) {
	lock, err := openManagedJournal()
	if err != nil {
		return ManagedHostResult{}, err
	}
	defer lock.Close()
	if err := requireManagedAuthorization(intent); err != nil {
		return ManagedHostResult{}, err
	}
	record, err := loadManagedRecord("operation.json")
	if err != nil || record.Intent != intent {
		return ManagedHostResult{}, fmt.Errorf("the recorded trial does not match this confirmation")
	}
	if record.Phase == "kept" {
		return finishKeepingManagedHost(ctx, record)
	}
	boot, bootErr := managedHostBoot()
	uptime, clockErr := managedHostUptime()
	if record.Phase != "awaiting-access" || bootErr != nil || clockErr != nil ||
		boot != record.BootID || !time.Now().Before(record.Deadline) || uptime >= record.BootDeadline {
		return ManagedHostResult{}, fmt.Errorf("the managed network trial is no longer awaiting confirmation")
	}
	if err := requireManagedProviderLock(record); err != nil {
		return ManagedHostResult{}, err
	}
	if err := verifyManagedGateway(ctx, hostCommand, record.Plan); err != nil {
		return ManagedHostResult{}, err
	}
	if err := verifyManagedGuestAttachment(ctx, record); err != nil {
		return ManagedHostResult{}, err
	}
	record.Phase = "kept"
	if err := saveManagedRecord(record); err != nil {
		return ManagedHostResult{}, err
	}
	return finishKeepingManagedHost(ctx, record)
}

// Recovery can finish releasing the provider lock after the keep decision
// has been persisted, including after a host restart.
func finishKeepingManagedHost(ctx context.Context, record managedHostRecord) (ManagedHostResult, error) {
	if record.Token == "" {
		return record.result(), nil
	}
	token, err := os.ReadFile("/etc/pve/sdn/.lock")
	if err != nil && !os.IsNotExist(err) {
		return ManagedHostResult{}, err
	}
	if err == nil && strings.TrimSpace(string(token)) == record.Token {
		if _, err := hostCommand(ctx, "pvesh", "delete", sdnRoot+"/lock", "--lock-token", record.Token); err != nil {
			return ManagedHostResult{}, err
		}
	}
	record.Token = ""
	if err := saveManagedRecord(record); err != nil {
		return ManagedHostResult{}, err
	}
	return record.result(), nil
}
