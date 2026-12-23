//go:build linux

package managedhome

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// ObserveLocalStorageMirror combines the existing disk observer with the
// post-package pool inventory. It makes no changes to the host.
func ObserveLocalStorageMirror(ctx context.Context) (StorageMirrorObservation, error) {
	host, err := ObserveLocalFreshHost(ctx)
	if err != nil {
		return StorageMirrorObservation{}, err
	}
	if !host.ZFSPresent {
		return StorageMirrorObservation{}, fmt.Errorf("OpenZFS is not installed on this storage host")
	}
	output, err := exec.CommandContext(ctx, "zpool", "list", "-H", "-o", "name").Output()
	if err != nil {
		return StorageMirrorObservation{}, fmt.Errorf("storage pools could not be read: %w", err)
	}
	var pools []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if line != "" {
			pools = append(pools, line)
		}
	}
	return StorageMirrorObservation{Host: host, Pools: pools}, nil
}
