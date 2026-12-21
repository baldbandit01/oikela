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
		{"first server name conflicts", strings.Replace(incusServer, `"server_name":"compute-one"`, `"server_name":"compute-two","server_name":"compute-one"`, 1), incusResources, "compute-one"},
		{"last server name conflicts", strings.Replace(incusServer, `"server_name":"compute-one"`, `"server_name":"compute-one","server_name":"compute-two"`, 1), incusResources, "compute-one"},
		{"server name case variant", strings.Replace(incusServer, `"server_name":"compute-one"`, `"Server_Name":"compute-two","server_name":"compute-one"`, 1), incusResources, "compute-one"},
		{"single server name case variant", strings.Replace(incusServer, `"server_name":"compute-one"`, `"Server_Name":"compute-one"`, 1), incusResources, "compute-one"},
		{"single Unicode server name variant", strings.Replace(incusServer, `"server_name":"compute-one"`, `"ſerver_name":"compute-one"`, 1), incusResources, "compute-one"},
		{"Unicode server name collision first", strings.Replace(incusServer, `"server_name":"compute-one"`, `"ſerver_name":"compute-two","server_name":"compute-one"`, 1), incusResources, "compute-one"},
		{"Unicode server name collision last", strings.Replace(incusServer, `"server_name":"compute-one"`, `"server_name":"compute-one","ſerver_name":"compute-two"`, 1), incusResources, "compute-one"},
		{"first CPU total conflicts", incusServer, strings.Replace(incusResources, `"cpu":{"total":8}`, `"cpu":{"total":0,"total":8}`, 1), "compute-one"},
		{"last CPU total conflicts", incusServer, strings.Replace(incusResources, `"cpu":{"total":8}`, `"cpu":{"total":8,"total":0}`, 1), "compute-one"},
		{"CPU total case variant", incusServer, strings.Replace(incusResources, `"cpu":{"total":8}`, `"cpu":{"Total":0,"total":8}`, 1), "compute-one"},
		{"single CPU total case variant", incusServer, strings.Replace(incusResources, `"cpu":{"total":8}`, `"cpu":{"Total":8}`, 1), "compute-one"},
		{"duplicate CPU object", incusServer, strings.Replace(incusResources, `"cpu":{"total":8}`, `"cpu":{"total":0},"cpu":{"total":8}`, 1), "compute-one"},
		{"metadata case variant", strings.Replace(incusServer, `"metadata":`, `"Metadata":{},"metadata":`, 1), incusResources, "compute-one"},
		{"server error code", strings.Replace(incusServer, `"metadata":`, `"error_code":500,"metadata":`, 1), incusResources, "compute-one"},
		{"resource error code", incusServer, strings.Replace(incusResources, `"metadata":`, `"error_code":500,"metadata":`, 1), "compute-one"},
		{"server error text", strings.Replace(incusServer, `"metadata":`, `"error":"failed","metadata":`, 1), incusResources, "compute-one"},
		{"resource error text", incusServer, strings.Replace(incusResources, `"metadata":`, `"error":"failed","metadata":`, 1), "compute-one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseIncusCompute([]byte(tc.server), []byte(tc.resources), tc.selected); err == nil {
				t.Fatal("uncertain compute inventory was accepted")
			}
		})
	}
	serverWithUnrelatedFields := strings.Replace(incusServer, `"metadata":`, `"error_code":0,"error":"","metadata":`, 1)
	resourcesWithUnrelatedFields := strings.Replace(incusResources, `"cpu":{"total":8}`, `"cpu":{"total":8,"architecture":"x86_64"}`, 1)
	if _, err := ParseIncusCompute([]byte(serverWithUnrelatedFields), []byte(resourcesWithUnrelatedFields), "compute-one"); err != nil {
		t.Fatalf("successful response with unrelated fields rejected: %v", err)
	}
}

func TestIncusRejectsNoncanonicalConsumedKeys(t *testing.T) {
	for _, tc := range []struct{ name, response string }{
		{"single ASCII server key", strings.Replace(incusServer, `"server_name":`, `"Server_Name":`, 1)},
		{"single Unicode server key", strings.Replace(incusServer, `"server_name":`, `"ſerver_name":`, 1)},
		{"single CPU total key", strings.Replace(incusResources, `"total":8`, `"Total":8`, 1)},
		{"single enclosing object key", strings.Replace(incusResources, `"cpu":`, `"CPU":`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := incusUniqueKeys([]byte(tc.response)); err == nil {
				t.Fatal("noncanonical consumed key escaped validation")
			}
		})
	}
}
