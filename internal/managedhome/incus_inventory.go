package managedhome

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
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
		Error      *string         `json:"error"`
		ErrorCode  *int            `json:"error_code"`
	}
	if err := incusUniqueKeys(response); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(response))
	if err := decoder.Decode(&envelope); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("compute response contains extra data")
	}
	if envelope.Type != "sync" || envelope.StatusCode != 200 || len(envelope.Metadata) == 0 || string(envelope.Metadata) == "null" ||
		(envelope.Error != nil && *envelope.Error != "") || (envelope.ErrorCode != nil && *envelope.ErrorCode != 0) {
		return fmt.Errorf("compute response is not a successful observation")
	}
	return json.Unmarshal(envelope.Metadata, destination)
}

// Reject conflicting JSON fields before Go's decoder can silently choose the
// last value. Case variants are ambiguous because Go struct matching folds case.
func incusUniqueKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := incusUniqueValue(decoder, ""); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("compute response contains extra data")
	}
	return nil
}

func incusUniqueValue(decoder *json.Decoder, path string) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch token {
	case json.Delim('{'):
		var seen []string
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("compute response has an invalid field")
			}
			for _, previous := range seen {
				if strings.EqualFold(key, previous) {
					return fmt.Errorf("compute response has conflicting fields")
				}
			}
			for _, canonical := range incusExpectedKeys(path) {
				if strings.EqualFold(key, canonical) && key != canonical {
					return fmt.Errorf("compute response has a noncanonical field")
				}
			}
			seen = append(seen, key)
			if err := incusUniqueValue(decoder, path+"/"+key); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	case json.Delim('['):
		for decoder.More() {
			if err := incusUniqueValue(decoder, path); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	default:
		return nil
	}
}

func incusExpectedKeys(path string) []string {
	switch path {
	case "":
		return []string{"type", "status_code", "metadata", "error", "error_code"}
	case "/metadata":
		return []string{"environment", "cpu", "memory", "project", "name", "location", "type", "expanded_config"}
	case "/metadata/environment":
		return []string{"server", "server_name"}
	case "/metadata/cpu", "/metadata/memory":
		return []string{"total"}
	case "/metadata/expanded_config":
		return []string{"limits.cpu", "limits.memory"}
	default:
		return nil
	}
}
