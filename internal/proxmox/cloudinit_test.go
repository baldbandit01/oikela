package proxmox

import "testing"

func TestVerifyCloudInit(t *testing.T) {
	for _, data := range []string{
		`{"status":"running","errors":[]}`,
		`{"status":"done","errors":["failed"]}`,
		`{"status":"done","errors":[],"modules-final":{"errors":["failed"]}}`,
		`{"status":"done"}`,
		`{"status":"done","errors":null}`,
	} {
		if err := VerifyCloudInit([]byte(data)); err == nil {
			t.Fatalf("accepted incomplete or failed Cloud-Init: %s", data)
		}
	}
	if err := VerifyCloudInit([]byte(`{"status":"done","errors":[],"modules-final":{"errors":[]}}`)); err != nil {
		t.Fatal(err)
	}
}
