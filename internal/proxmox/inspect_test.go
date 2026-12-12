package proxmox

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestInspectUsesOnlyGETAndProducesSnapshot(t *testing.T) {
	claims := []byte(`{"allocated_ipv4":[],"allocated_ipv4_networks":[],"reserved_memory_mib":512,"reserved_disk_gib":1}`)
	for _, denied := range []bool{false, true} {
		r, err := NewReader("https://pve.example:8006", "audit@pve!fixture=secret", nil)
		if err != nil {
			t.Fatal(err)
		}
		data := map[string]string{
			"/nodes":                     `[{"node":"example-pve","status":"online"}]`,
			"/cluster/resources?type=vm": `[{"type":"qemu","vmid":110}]`,
			"/nodes/example-pve/status":  `{"memory":{"available":4294967296}}`,
			"/nodes/example-pve/network": `[{"address":"10.77.20.1","netmask":"255.255.255.0"}]`,
			"/nodes/example-pve/storage": `[{"storage":"local-zfs","active":1,"enabled":true,"avail":107374182400,"content":"images"}]`,
		}
		calls := 0
		r.client.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			path := req.URL.RequestURI()
			if req.Method != "GET" || !strings.HasPrefix(path, "/api2/json") ||
				req.Header.Get("Authorization") != "PVEAPIToken=audit@pve!fixture=secret" {
				t.Fatalf("incorrect read request")
			}
			body, ok := data[strings.TrimPrefix(path, "/api2/json")]
			if !ok {
				t.Fatalf("unexpected endpoint %s", path)
			}
			if denied {
				return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("secret"))}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":` + body + `}`))}, nil
		})
		s, err := r.Inspect(context.Background(), "example-pve", claims)
		if denied {
			if err == nil || !strings.Contains(err.Error(), "403") || strings.Contains(err.Error(), "secret") || calls != 1 {
				t.Fatalf("denied audit did not stop safely: %v", err)
			}
			continue
		}
		if err != nil || calls != 5 || s.Memory != 3584 || s.Storage["local-zfs"].GiB != 99 ||
			!slices.Equal(s.Networks, []string{"10.77.20.0/24"}) || !slices.Equal(s.IDs, []int{110}) {
			t.Fatalf("unexpected snapshot: %+v, error %v", s, err)
		}
	}
}
