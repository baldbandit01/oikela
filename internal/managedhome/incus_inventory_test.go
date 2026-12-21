package managedhome

import (
	"strings"
	"testing"
)

const incusServer = `{"type":"sync","status_code":200,"metadata":{"environment":{"server":"incus","server_name":"compute-one"}}}`
const incusResources = `{"type":"sync","status_code":200,"metadata":{"cpu":{"total":8},"memory":{"total":17179869184}}}`

func TestParseIncusCompute(t *testing.T) {
	got, err := ParseIncusCompute([]byte(incusServer), []byte(incusResources), "compute-one")
	if err != nil {
		t.Fatal(err)
	}
	if got != (IncusCompute{"compute-one", 8, 17179869184}) {
		t.Fatalf("unexpected physical resources: %#v", got)
	}
	for _, tc := range []struct {
		name, server, resources, selected string
	}{
		{"different selected host", incusServer, incusResources, "compute-two"},
		{"non-Incus server", strings.Replace(incusServer, `"server":"incus"`, `"server":"other"`, 1), incusResources, "compute-one"},
		{"failed server response", strings.Replace(incusServer, `"status_code":200`, `"status_code":503`, 1), incusResources, "compute-one"},
		{"missing CPU total", incusServer, strings.Replace(incusResources, `"cpu":{"total":8}`, `"cpu":{}`, 1), "compute-one"},
		{"zero memory", incusServer, strings.Replace(incusResources, `"total":17179869184`, `"total":0`, 1), "compute-one"},
		{"negative CPU", incusServer, strings.Replace(incusResources, `"total":8`, `"total":-1`, 1), "compute-one"},
		{"extra response", incusServer, incusResources + `{}`, "compute-one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseIncusCompute([]byte(tc.server), []byte(tc.resources), tc.selected); err == nil {
				t.Fatal("uncertain compute inventory was accepted")
			}
		})
	}
}
