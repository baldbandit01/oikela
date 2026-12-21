package managedhome

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// IncusCompute is an observation of physical resources on one selected
// server. Totals are not the capacity available to a new household.
type IncusCompute struct {
	ServerName  string
	CPUThreads  uint64
	MemoryBytes uint64
}

// ParseIncusCompute reads supplied GET /1.0 and GET /1.0/resources responses.
// The caller must separately verify transport, server identity, the grant and
// observation freshness. An exact server-name match is only one check.
func ParseIncusCompute(serverResponse, resourcesResponse []byte, selectedName string) (IncusCompute, error) {
	if selectedName == "" {
		return IncusCompute{}, fmt.Errorf("select a compute host before reviewing its resources")
	}
	var server struct {
		Environment struct {
			Server     string `json:"server"`
			ServerName string `json:"server_name"`
		} `json:"environment"`
	}
	if err := incusMetadata(serverResponse, &server); err != nil || server.Environment.Server != "incus" || server.Environment.ServerName != selectedName {
		return IncusCompute{}, fmt.Errorf("the selected compute host could not be verified")
	}
	var resources struct {
		CPU struct {
			Total *uint64 `json:"total"`
		} `json:"cpu"`
		Memory struct {
			Total *uint64 `json:"total"`
		} `json:"memory"`
	}
	if err := incusMetadata(resourcesResponse, &resources); err != nil || resources.CPU.Total == nil || resources.Memory.Total == nil ||
		*resources.CPU.Total == 0 || *resources.Memory.Total == 0 {
		return IncusCompute{}, fmt.Errorf("compute CPU and memory totals could not be verified")
	}
	return IncusCompute{selectedName, *resources.CPU.Total, *resources.Memory.Total}, nil
}

func incusMetadata(response []byte, destination any) error {
	var envelope struct {
		Type       string          `json:"type"`
		StatusCode int             `json:"status_code"`
		Metadata   json.RawMessage `json:"metadata"`
	}
	decoder := json.NewDecoder(bytes.NewReader(response))
	if err := decoder.Decode(&envelope); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("compute response contains extra data")
	}
	if envelope.Type != "sync" || envelope.StatusCode != 200 || len(envelope.Metadata) == 0 || string(envelope.Metadata) == "null" {
		return fmt.Errorf("compute response is not a successful observation")
	}
	return json.Unmarshal(envelope.Metadata, destination)
}
