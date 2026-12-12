// Package photos defines the pinned reference Photos deployment.
package photos

import (
	_ "embed"
	"fmt"
	"regexp"

	"oikela/internal/household"
)

const Version = "v3.4.2"

//go:embed prepare.sh
var preparation string

var operationID = regexp.MustCompile(`^[a-f0-9]{24}$`)

// PrepareScript installs the release-bound service on an already verified fresh
// household workload. It does not expose the application or perform owner setup.
func PrepareScript(operation string) (string, error) {
	if !operationID.MatchString(operation) {
		return "", fmt.Errorf("invalid Photos workload operation")
	}
	foundation, err := household.PrepareRuntimeScript(operation)
	if err != nil {
		return "", err
	}
	return foundation + "\n" + preparation, nil
}
