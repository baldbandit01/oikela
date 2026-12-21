package proxmox

import (
	"bytes"
	"encoding/pem"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicProviderCA(t *testing.T) {
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	der := server.Certificate().Raw
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	ignored := [][]byte{
		[]byte("fixture marker\n"),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("fixture marker")}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("fixture marker")}),
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: map[string]string{"Note": "fixture marker"}, Bytes: der}),
	}
	if public, err := PublicProviderCA(nil); err != nil || public != nil {
		t.Fatal("absent bundle should retain system trust")
	}
	for i, extra := range ignored {
		if public, err := PublicProviderCA(extra); err == nil || public != nil || strings.Contains(err.Error(), "fixture marker") {
			t.Fatalf("invalid input %d did not stop safely", i)
		}
		mixed := bytes.Join([][]byte{extra, cert, extra, cert, extra}, nil)
		public, err := PublicProviderCA(mixed)
		if err != nil || !bytes.Equal(public, bytes.Repeat(cert, 2)) {
			t.Fatalf("unexpected retained material for input %d", i)
		}
	}
}
