package proxmox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const HomeMemoryMiB = 6144
const HomeDiskGiB = 8

type homeResources struct {
	memory, disk   int
	status, digest string
	autoBoot       bool
}

func (r *Reader) homeTarget(plan WorkloadPlan, approval string) (string, error) {
	review, err := plan.Review()
	if err != nil || plan.Kind != "qemu" || plan.OperationID == "" || plan.Controller || !plan.Boot || r.origin != plan.Origin || approval != review.Digest {
		return "", fmt.Errorf("the household workload approval is invalid")
	}
	return "/nodes/" + plan.Node + "/qemu/" + strconv.Itoa(plan.VMID), nil
}

func (r *Reader) observeHomeResources(ctx context.Context, plan WorkloadPlan, target string, allowAutoBoot bool) (homeResources, error) {
	var config map[string]json.RawMessage
	var observed struct{ Status string }
	if err := r.get(ctx, target+"/config", &config); err != nil {
		return homeResources{}, err
	}
	if err := r.get(ctx, target+"/status/current", &observed); err != nil {
		return homeResources{}, err
	}
	var name, digest string
	if json.Unmarshal(config["name"], &name) != nil || name != plan.Name || json.Unmarshal(config["digest"], &digest) != nil || len(digest) != 40 {
		return homeResources{}, fmt.Errorf("unconfirmed household workload identity or configuration version")
	}
	mem, err := strconv.Atoi(strings.Trim(string(config["memory"]), `"`))
	if err != nil || (mem != 2048 && mem != HomeMemoryMiB) {
		return homeResources{}, fmt.Errorf("unreviewed workload memory")
	}
	var disk string
	if json.Unmarshal(config["scsi0"], &disk) != nil {
		return homeResources{}, fmt.Errorf("unreviewed workload disk")
	}
	var gib int
	for _, item := range strings.Split(disk, ",") {
		if size, ok := strings.CutPrefix(item, "size="); ok && strings.HasSuffix(size, "G") {
			gib, _ = strconv.Atoi(strings.TrimSuffix(size, "G"))
		}
	}
	if gib != 3 && gib != HomeDiskGiB {
		return homeResources{}, fmt.Errorf("unreviewed workload disk size")
	}
	if observed.Status != "running" && observed.Status != "stopped" {
		return homeResources{}, fmt.Errorf("workload state is unconfirmed")
	}
	var autoBoot statusFlag
	if json.Unmarshal(config["onboot"], &autoBoot) != nil || (!allowAutoBoot && bool(autoBoot)) {
		return homeResources{}, fmt.Errorf("unreviewed household startup configuration")
	}
	config["memory"] = json.RawMessage("2048") // Compare the rest against the original reviewed configuration.
	if err := checkWorkloadConfig(plan, config); err != nil {
		return homeResources{}, err
	}
	plan.AutoBoot = bool(autoBoot)
	if err := checkWorkloadNetwork(plan, config); err != nil {
		return homeResources{}, err
	}
	if err := checkWorkloadStorage(plan, config); err != nil {
		return homeResources{}, err
	}
	return homeResources{memory: mem, disk: gib, status: observed.Status, digest: digest, autoBoot: bool(autoBoot)}, nil
}

// PrepareHomeResources expands the operation-owned environment VM to the
// reviewed minimum household service profile, without changing its placement.
// Each mutation is preceded by observation of the exact recorded guest.
func (r *Reader) PrepareHomeResources(ctx context.Context, plan WorkloadPlan, approval string) error {
	target, err := r.homeTarget(plan, approval)
	if err != nil {
		return err
	}
	observe := func() (homeResources, error) { return r.observeHomeResources(ctx, plan, target, false) }
	current, err := observe()
	if err != nil {
		return err
	}
	if current.memory != HomeMemoryMiB || current.disk != HomeDiskGiB {
		if current.status == "running" {
			var task string
			if err := r.request(ctx, http.MethodPost, target+"/status/shutdown", url.Values{"timeout": {"60"}}, &task); err != nil {
				return err
			}
			if err := r.waitWorkloadTask(ctx, plan.Node, task); err != nil {
				return err
			}
		}
		current, err = observe()
		if err != nil || current.status != "stopped" {
			return fmt.Errorf("the household workload must be confirmed stopped before expanding it")
		}
		if current.disk != HomeDiskGiB {
			var task string
			if err := r.request(ctx, http.MethodPut, target+"/resize", url.Values{"disk": {"scsi0"}, "size": {strconv.Itoa(HomeDiskGiB) + "G"}, "digest": {current.digest}}, &task); err != nil {
				return err
			}
			if err := r.waitWorkloadTask(ctx, plan.Node, task); err != nil {
				return err
			}
		}
		current, err = observe()
		if err != nil || current.disk != HomeDiskGiB || current.status != "stopped" {
			return fmt.Errorf("the expanded household disk could not be confirmed")
		}
		if current.memory != HomeMemoryMiB {
			if err := r.request(ctx, http.MethodPut, target+"/config", url.Values{"memory": {strconv.Itoa(HomeMemoryMiB)}, "digest": {current.digest}}, nil); err != nil {
				return err
			}
		}
	}
	current, err = observe()
	if err != nil || current.memory != HomeMemoryMiB || current.disk != HomeDiskGiB {
		return fmt.Errorf("the final reviewed household resources could not be confirmed")
	}
	if current.status == "stopped" {
		if _, err := r.startWorkload(ctx, plan, target); err != nil {
			return err
		}
	}
	current, err = observe()
	if err != nil || current.status != "running" || current.memory != HomeMemoryMiB || current.disk != HomeDiskGiB {
		return fmt.Errorf("the prepared household workload is unconfirmed")
	}
	return nil
}

// EnableHomeStartup is the final provider change for an established home.
// It uses the guest's current configuration digest and preserves all other
// settings. A retry accepts only a confirmed, already applied startup flag.
func (r *Reader) EnableHomeStartup(ctx context.Context, plan WorkloadPlan, approval string) error {
	target, err := r.homeTarget(plan, approval)
	if err != nil {
		return err
	}
	check := func() (homeResources, error) {
		current, err := r.observeHomeResources(ctx, plan, target, true)
		if err == nil && (current.status != "running" || current.memory != HomeMemoryMiB || current.disk != HomeDiskGiB) {
			err = fmt.Errorf("the prepared household workload must be confirmed before enabling startup")
		}
		return current, err
	}
	current, err := check()
	if err != nil {
		return err
	}
	if current.autoBoot {
		return nil
	}
	if err := r.request(ctx, http.MethodPut, target+"/config", url.Values{"onboot": {"1"}, "digest": {current.digest}}, nil); err != nil {
		return err
	}
	current, err = check()
	if err != nil {
		return err
	}
	if !current.autoBoot {
		return fmt.Errorf("automatic household startup could not be confirmed")
	}
	return nil
}
