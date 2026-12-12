//go:build linux

package proxmox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const managedJournalDir = "/var/lib/oikela/managed-network"
const managedRecoveryTimer = "oikela-managed-network-recover.timer"
const sdnRoot = "/cluster/sdn"

type managedHostRecord struct {
	Intent       ManagedHostIntent
	Plan         ManagedSegment
	Phase        string
	BootID       string
	Deadline     time.Time
	BootDeadline time.Duration
	Token        string
}

func (r managedHostRecord) result() ManagedHostResult {
	return ManagedHostResult{r.Intent, r.Plan, r.Phase, r.Deadline}
}

func managedHostBoot() (string, error) {
	data, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(data)), err
}

func managedHostUptime() (time.Duration, error) {
	var value unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &value); err != nil {
		return 0, err
	}
	return time.Duration(value.Nano()), nil
}

func requireManagedProviderLock(record managedHostRecord) error {
	token, err := os.ReadFile("/etc/pve/sdn/.lock")
	if err != nil || record.Token == "" || string(token) != record.Token {
		return fmt.Errorf("the managed operation no longer owns the provider lock")
	}
	return nil
}

func openManagedJournal() (*os.File, error) {
	if os.Geteuid() != 0 {
		return nil, fmt.Errorf("managed network operations require the host installer")
	}
	if err := os.MkdirAll(managedJournalDir, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(managedJournalDir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, fmt.Errorf("managed network journal is not private")
	}
	lock, err := os.OpenFile(filepath.Join(managedJournalDir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("a managed network operation is already running")
	}
	return lock, nil
}

func loadManagedRecord(name string) (managedHostRecord, error) {
	var record managedHostRecord
	data, err := os.ReadFile(filepath.Join(managedJournalDir, name))
	if errors.Is(err, os.ErrNotExist) {
		return record, nil
	}
	if err != nil {
		return record, err
	}
	return record, json.Unmarshal(data, &record)
}

func archiveManagedRecord(record managedHostRecord) error {
	if record.Phase != "rolled-back" || record.Token != "" || !operationID.MatchString(record.Intent.Operation) {
		return fmt.Errorf("the managed operation still requires reconciliation")
	}
	destination := filepath.Join(managedJournalDir, record.Intent.Operation+".json")
	source := filepath.Join(managedJournalDir, "operation.json")
	if err := unix.Renameat2(unix.AT_FDCWD, source, unix.AT_FDCWD, destination, unix.RENAME_NOREPLACE); err != nil {
		return err
	}
	dir, err := os.Open(managedJournalDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func saveManagedRecord(record managedHostRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(managedJournalDir, ".operation-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(managedJournalDir, "operation.json")); err != nil {
		return err
	}
	dir, err := os.Open(managedJournalDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func pveHostJSON(ctx context.Context, run managedHostCommand, dst any, args ...string) error {
	raw, err := run(ctx, "pvesh", append(args, "--output-format", "json")...)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

func requireEmptySDN(ctx context.Context, run managedHostCommand) error {
	for _, kind := range []string{"zones", "vnets"} {
		var inventory []json.RawMessage
		if err := pveHostJSON(ctx, run, &inventory, "get", sdnRoot+"/"+kind, "--running", "1"); err != nil {
			return err
		}
		if len(inventory) != 0 {
			return fmt.Errorf("managed activation currently requires an empty native SDN inventory")
		}
	}
	return nil
}

func requireVacantManagedVM(ctx context.Context, run managedHostCommand, vmid int) error {
	var available string
	if err := pveHostJSON(ctx, run, &available, "get", "/cluster/nextid", "--vmid", strconv.Itoa(vmid)); err != nil {
		return err
	}
	if available != strconv.Itoa(vmid) {
		return fmt.Errorf("the reserved household workload number is unavailable")
	}
	return nil
}

func stageManagedSegment(ctx context.Context, run managedHostCommand, record managedHostRecord) error {
	plan := record.Plan
	mutations := [][]string{
		{"create", sdnRoot + "/zones", "--type", "simple", "--zone", plan.Zone, "--nodes", plan.Node},
		{"create", sdnRoot + "/vnets", "--vnet", plan.VNet, "--zone", plan.Zone},
		{"create", sdnRoot + "/vnets/" + plan.VNet + "/subnets", "--type", "subnet", "--subnet", plan.Subnet.String(), "--gateway", plan.Gateway.String(), "--snat", "0"},
		{"set", sdnRoot, "--release-lock", "0"},
	}
	for _, args := range mutations {
		if err := requireManagedProviderLock(record); err != nil {
			return err
		}
		if _, err := run(ctx, "pvesh", append(args, "--lock-token", record.Token)...); err != nil {
			return err
		}
	}
	return nil
}

func verifyManagedGateway(ctx context.Context, run managedHostCommand, plan ManagedSegment) error {
	raw, err := run(ctx, "ip", "-j", "-4", "addr", "show", "dev", plan.VNet)
	if err != nil {
		return err
	}
	var interfaces []struct {
		Ifname    string
		Addresses []struct {
			Local     string
			Prefixlen int
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(raw, &interfaces); err != nil || len(interfaces) != 1 || interfaces[0].Ifname != plan.VNet ||
		len(interfaces[0].Addresses) != 1 || interfaces[0].Addresses[0].Local != plan.Gateway.String() ||
		interfaces[0].Addresses[0].Prefixlen != plan.Subnet.Bits() {
		return fmt.Errorf("the applied managed segment did not receive its reviewed gateway")
	}
	return nil
}

// ApplyManagedHost applies only an isolated segment. The enrolled recovery
// timer must already be active. The caller receives an unsettled operation;
// product activation requires independent access proof and reconciliation.
func ApplyManagedHost(ctx context.Context, intent ManagedHostIntent) (ManagedHostResult, error) {
	return applyManagedHost(ctx, intent, false)
}

func applyManagedHost(ctx context.Context, intent ManagedHostIntent, requireAuthorization bool) (ManagedHostResult, error) {
	if intent.VMID < 100 || intent.VMID > 999999999 {
		return ManagedHostResult{}, fmt.Errorf("invalid reserved household workload number")
	}
	if _, err := PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil); err != nil {
		return ManagedHostResult{}, err
	}
	lock, err := openManagedJournal()
	if err != nil {
		return ManagedHostResult{}, err
	}
	defer lock.Close()
	if requireAuthorization {
		if err := requireManagedAuthorization(intent); err != nil {
			return ManagedHostResult{}, err
		}
	}
	previous, err := loadManagedRecord(intent.Operation + ".json")
	if err != nil {
		return ManagedHostResult{}, err
	}
	if previous.Phase != "" {
		if previous.Intent != intent || previous.Phase != "rolled-back" {
			return ManagedHostResult{}, fmt.Errorf("the operation ID already belongs to another reviewed network")
		}
		return previous.result(), nil
	}
	record, err := loadManagedRecord("operation.json")
	if err != nil {
		return ManagedHostResult{}, err
	}
	if record.Phase != "" {
		if record.Intent == intent {
			return record.result(), nil
		}
		if record.Intent.Operation == intent.Operation {
			return ManagedHostResult{}, fmt.Errorf("the operation ID already belongs to another reviewed network")
		}
		if record.Phase != "rolled-back" {
			return ManagedHostResult{}, fmt.Errorf("reconcile the recorded managed network operation before beginning another")
		}
		if err := archiveManagedRecord(record); err != nil {
			return ManagedHostResult{}, err
		}
	}
	if _, err := hostCommand(ctx, "systemctl", "is-enabled", "--quiet", managedRecoveryTimer); err != nil {
		return ManagedHostResult{}, err
	}
	if _, err := hostCommand(ctx, "systemctl", "is-active", "--quiet", managedRecoveryTimer); err != nil {
		return ManagedHostResult{}, err
	}
	plan, err := ReviewManagedHost(ctx, intent.Node, intent.Operation, intent.Allocation)
	if err != nil {
		return ManagedHostResult{}, err
	}
	if err := requireEmptySDN(ctx, hostCommand); err != nil {
		return ManagedHostResult{}, err
	}
	if err := requireVacantManagedVM(ctx, hostCommand, intent.VMID); err != nil {
		return ManagedHostResult{}, err
	}
	boot, err := managedHostBoot()
	if err != nil {
		return ManagedHostResult{}, err
	}
	uptime, err := managedHostUptime()
	if err != nil {
		return ManagedHostResult{}, err
	}
	record = managedHostRecord{Intent: intent, Plan: plan, Phase: "locking", BootID: boot, Deadline: time.Now().UTC().Add(5 * time.Minute), BootDeadline: uptime + 5*time.Minute}
	if err := saveManagedRecord(record); err != nil {
		return ManagedHostResult{}, err
	}
	if err := pveHostJSON(ctx, hostCommand, &record.Token, "create", sdnRoot+"/lock", "--allow-pending", "0"); err != nil {
		return ManagedHostResult{}, err
	}
	if record.Token == "" {
		return ManagedHostResult{}, fmt.Errorf("provider returned no SDN lock credential")
	}
	record.Phase = "locked"
	if err := saveManagedRecord(record); err != nil {
		return ManagedHostResult{}, err
	}
	if err := requireManagedProviderLock(record); err != nil {
		return record.result(), err
	}
	review, err := ReviewManagedHost(ctx, intent.Node, intent.Operation, intent.Allocation)
	if err != nil || review != plan {
		return record.result(), fmt.Errorf("managed network inventory changed after obtaining the provider lock")
	}
	if err := requireEmptySDN(ctx, hostCommand); err != nil {
		return record.result(), err
	}
	if err := requireVacantManagedVM(ctx, hostCommand, intent.VMID); err != nil {
		return record.result(), err
	}
	record.Phase = "applying"
	if err := saveManagedRecord(record); err != nil {
		return record.result(), err
	}
	if err := stageManagedSegment(ctx, hostCommand, record); err != nil {
		return record.result(), err
	}
	if err := verifyManagedGateway(ctx, hostCommand, plan); err != nil {
		return record.result(), err
	}
	record.Phase = "awaiting-access"
	if err := saveManagedRecord(record); err != nil {
		return record.result(), err
	}
	return record.result(), nil
}

func managedResourceExists(ctx context.Context, run managedHostCommand, path, key, name string) (bool, error) {
	var rows []map[string]json.RawMessage
	if err := pveHostJSON(ctx, run, &rows, "get", path, "--pending", "1"); err != nil {
		return false, err
	}
	for _, row := range rows {
		var id, state string
		_ = json.Unmarshal(row[key], &id)
		_ = json.Unmarshal(row["state"], &state)
		if id == name && state != "deleted" {
			return true, nil
		}
	}
	return false, nil
}

func removeUnsettledVM(ctx context.Context, run managedHostCommand, record managedHostRecord) error {
	id := strconv.Itoa(record.Intent.VMID)
	// The provider has one node and the exact ID was vacant before staging.
	// Never delete a VM merely because its ID or network happens to match.
	if _, err := os.Lstat("/etc/pve/lxc/" + id + ".conf"); !os.IsNotExist(err) {
		return fmt.Errorf("an unexpected container occupies the reviewed workload number")
	}
	if _, err := os.Lstat("/etc/pve/qemu-server/" + id + ".conf"); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	var cfg struct{ Description, Net0 string }
	if err := pveHostJSON(ctx, run, &cfg, "get", "/nodes/"+record.Plan.Node+"/qemu/"+id+"/config"); err != nil {
		return err
	}
	if cfg.Description != "Oikela operation "+record.Intent.Operation {
		return fmt.Errorf("the workload no longer has its recorded ownership marker")
	}
	attached := false
	for _, field := range strings.Split(cfg.Net0, ",") {
		attached = attached || field == "bridge="+record.Plan.VNet
	}
	if !attached {
		return fmt.Errorf("the workload no longer has its reviewed network attachment")
	}
	status, err := run(ctx, "qm", "status", id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(status)) != "status: stopped" {
		if _, err := run(ctx, "qm", "stop", id, "--timeout", "20"); err != nil {
			return err
		}
	}
	_, err = run(ctx, "qm", "destroy", id, "--purge", "1")
	return err
}

func restoreManagedSegment(ctx context.Context, run managedHostCommand, record managedHostRecord) error {
	if err := requireManagedProviderLock(record); err != nil {
		return err
	}
	if _, err := os.Lstat("/etc/network/interfaces.new"); !os.IsNotExist(err) {
		return fmt.Errorf("unrelated host network configuration is pending")
	}
	plan := record.Plan
	vnets := sdnRoot + "/vnets"
	zones := sdnRoot + "/zones"
	subnets := vnets + "/" + plan.VNet + "/subnets"
	subnetID := plan.Zone + "-" + plan.Subnet.Addr().String() + "-" + strconv.Itoa(plan.Subnet.Bits())
	if err := removeUnsettledVM(ctx, run, record); err != nil {
		return err
	}
	// Native staging remains protected by the operation's original lock.
	// Read back each exact object before deleting it, so an interrupted
	// rollback can resume after any individual delete.
	vnetExists, err := managedResourceExists(ctx, run, vnets, "vnet", plan.VNet)
	if err != nil {
		return err
	}
	if vnetExists {
		subnetExists, err := managedResourceExists(ctx, run, subnets, "subnet", subnetID)
		if err != nil {
			return err
		}
		if subnetExists {
			if _, err := run(ctx, "pvesh", "delete", subnets+"/"+subnetID, "--lock-token", record.Token); err != nil {
				return err
			}
		}
		if _, err := run(ctx, "pvesh", "delete", vnets+"/"+plan.VNet, "--lock-token", record.Token); err != nil {
			return err
		}
	}
	zoneExists, err := managedResourceExists(ctx, run, zones, "zone", plan.Zone)
	if err != nil {
		return err
	}
	if zoneExists {
		if _, err := run(ctx, "pvesh", "delete", zones+"/"+plan.Zone, "--lock-token", record.Token); err != nil {
			return err
		}
	}
	// Check again before the provider-wide apply in case the host was changed
	// independently while the rollback was preparing the exact SDN removals.
	if _, err := os.Lstat("/etc/network/interfaces.new"); !os.IsNotExist(err) {
		return fmt.Errorf("unrelated host network configuration is pending")
	}
	if _, err := run(ctx, "pvesh", "set", sdnRoot, "--lock-token", record.Token, "--release-lock", "0"); err != nil {
		return err
	}
	if err := requireEmptySDN(ctx, run); err != nil {
		return err
	}
	if _, err := os.Lstat("/sys/class/net/" + plan.VNet); !os.IsNotExist(err) {
		return fmt.Errorf("the managed segment interface still exists after rollback")
	}
	return nil
}

// RecoverManagedHost is called periodically by the enrolled systemd timer.
// A reboot invalidates every unconfirmed operation, even before its deadline.
func RecoverManagedHost(ctx context.Context) (ManagedHostResult, error) {
	lock, err := openManagedJournal()
	if err != nil {
		return ManagedHostResult{}, err
	}
	defer lock.Close()
	record, err := loadManagedRecord("operation.json")
	if err != nil || record.Phase == "" || record.Phase == "rolled-back" {
		return record.result(), err
	}
	if record.Phase == "kept" {
		return finishKeepingManagedHost(ctx, record)
	}
	expected, err := PlanManagedSegment(record.Intent.Node, record.Intent.Operation, record.Intent.Allocation, nil, nil)
	hostname, hostnameErr := os.Hostname()
	if err != nil || hostnameErr != nil || strings.SplitN(hostname, ".", 2)[0] != record.Intent.Node || expected != record.Plan ||
		record.Intent.VMID < 100 || record.Intent.VMID > 999999999 {
		return record.result(), fmt.Errorf("the recorded managed network scope cannot be verified")
	}
	boot, err := managedHostBoot()
	if err != nil {
		return record.result(), err
	}
	uptime, err := managedHostUptime()
	if err != nil {
		return record.result(), err
	}
	if boot == record.BootID && time.Now().Before(record.Deadline) && uptime < record.BootDeadline {
		return record.result(), nil
	}
	if record.Token == "" {
		return record.result(), fmt.Errorf("provider lock acquisition was interrupted before its credential was recorded")
	}
	if err := requireManagedProviderLock(record); err != nil {
		return record.result(), err
	}
	switch record.Phase {
	case "locked":
		// No mutation was started.
	case "applying", "awaiting-access":
		if err := restoreManagedSegment(ctx, hostCommand, record); err != nil {
			return record.result(), err
		}
	default:
		return record.result(), fmt.Errorf("unknown managed network recovery phase")
	}
	if _, err := hostCommand(ctx, "pvesh", "delete", sdnRoot+"/lock", "--lock-token", record.Token); err != nil {
		return record.result(), err
	}
	record.Token, record.Phase = "", "rolled-back"
	if err := saveManagedRecord(record); err != nil {
		return record.result(), err
	}
	return record.result(), nil
}

func cancelManagedHost(ctx context.Context, intent ManagedHostIntent) (ManagedHostResult, error) {
	lock, err := openManagedJournal()
	if err != nil {
		return ManagedHostResult{}, err
	}
	defer lock.Close()
	if err := requireManagedAuthorization(intent); err != nil {
		return ManagedHostResult{}, err
	}
	record, err := loadManagedRecord("operation.json")
	if err != nil {
		return ManagedHostResult{}, err
	}
	if record.Intent != intent {
		return ManagedHostResult{}, fmt.Errorf("there is no unsettled managed operation with this authorization")
	}
	if record.Phase == "rolled-back" {
		return record.result(), nil
	}
	if record.Phase == "kept" {
		return record.result(), fmt.Errorf("a kept segment is outside trial cancellation")
	}
	record.BootDeadline = 0
	if err := saveManagedRecord(record); err != nil {
		return record.result(), err
	}
	if err := lock.Close(); err != nil {
		return record.result(), err
	}
	return RecoverManagedHost(ctx)
}
