package proxmox

import (
	"encoding/json"
	"fmt"
)

// CloudInitStatus is run over the already pinned guest SSH connection.
const CloudInitStatus = `rc=0; cloud-init status --wait --format json || rc=$?; test "$rc" -eq 0 || test "$rc" -eq 2`

func VerifyCloudInit(data []byte) error {
	var status map[string]json.RawMessage
	if json.Unmarshal(data, &status) != nil || string(status["status"]) != "\"done\"" || !emptyCloudErrors(status["errors"]) {
		return fmt.Errorf("guest Cloud-Init did not complete cleanly")
	}
	for _, value := range status {
		if len(value) > 0 && value[0] == '{' {
			var phase map[string]json.RawMessage
			if json.Unmarshal(value, &phase) != nil {
				return fmt.Errorf("invalid Cloud-Init phase")
			}
			if problems, ok := phase["errors"]; ok && !emptyCloudErrors(problems) {
				return fmt.Errorf("guest Cloud-Init reported phase errors")
			}
		}
	}
	return nil
}

func emptyCloudErrors(data json.RawMessage) bool {
	var problems []json.RawMessage
	return json.Unmarshal(data, &problems) == nil && problems != nil && len(problems) == 0
}
