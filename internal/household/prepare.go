package household

import (
	_ "embed"
	"fmt"
)

//go:embed prepare.sh
var runtimePreparation string

// PrepareRuntimeScript establishes the operation-owned household filesystem and
// shared runtime. It does not create or enable any optional application.
// The caller has already verified the workload and reviewed its resources.
func PrepareRuntimeScript(operation string) (string, error) {
	if !operationID.MatchString(operation) {
		return "", fmt.Errorf("invalid household workload operation")
	}
	return "OIKELA_OPERATION=" + operation + "\n" + runtimePreparation, nil
}
