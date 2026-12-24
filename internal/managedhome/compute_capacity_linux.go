//go:build linux

package managedhome

import (
	"context"
	"encoding/json"
	"fmt"
)

type LocalComputeCapacityAgent struct{ LocalComputePoolAgent }

func (LocalComputeCapacityAgent) ReadCompute(ctx context.Context) ([]byte, []byte, []byte, error) {
	server, err := localComputeMetadata(ctx, "query", "/1.0")
	if err != nil {
		return nil, nil, nil, err
	}
	resources, err := localComputeMetadata(ctx, "query", "/1.0/resources")
	if err != nil {
		return nil, nil, nil, err
	}
	instances, err := localComputeMetadata(ctx, "list", "--all-projects", "--format", "json")
	return server, resources, instances, err
}

// The forced-local Incus CLI emits metadata without the HTTP envelope. Wrap
// only successful, strictly parsed local results for the shared API parsers.
func localComputeMetadata(ctx context.Context, args ...string) ([]byte, error) {
	raw, err := runLocalIncus(ctx, args...)
	if err != nil || incusUniqueKeys(raw) != nil || !json.Valid(raw) || string(raw) == "null" {
		return nil, fmt.Errorf("local Incus compute readback failed")
	}
	return json.Marshal(struct {
		Type       string          `json:"type"`
		StatusCode int             `json:"status_code"`
		Metadata   json.RawMessage `json:"metadata"`
	}{"sync", 200, raw})
}
