package household

import (
	"strings"
	"testing"
)

func TestPrepareRuntimeIsIndependentOfOptionalApplications(t *testing.T) {
	const id = "abcdef0123456789abcdef01"
	script, err := PrepareRuntimeScript(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"OIKELA_OPERATION=" + id, "test \"$(cat operation)\"", "docker-compose", "enable --now docker.service"} {
		if !strings.Contains(script, required) {
			t.Fatalf("shared runtime missing %q", required)
		}
	}
	for _, optional := range []string{"immich", "oikela-photos", "library", "compose.yaml", "photos"} {
		if strings.Contains(script, optional) {
			t.Fatalf("shared runtime depends on optional application %q", optional)
		}
	}
	if _, err := PrepareRuntimeScript("bad"); err == nil {
		t.Fatal("accepted unreviewed operation")
	}
}
