package resident

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

// Model two devices' distinct loopback interfaces without changing host routes
// or opening a non-loopback listener. This is synthetic addressing evidence,
// not qualification of a second physical device or private network.
func TestInstallerLoopbackDoesNotProvideAnotherDeviceManagement(t *testing.T) {
	c := openFixture(t, filepath.Join(t.TempDir(), "controller"))
	defer c.Close()
	if _, err := c.InitializeRecovery(); err != nil {
		t.Fatal(err)
	}
	listener := loopbackTestListener(t)
	host := listener.Addr().String()
	installer := &httptest.Server{Listener: listener, Config: &http.Server{
		Handler: Handler(c, host, "", "fixture", "", nil),
	}}
	installer.Start()
	defer installer.Close()

	// A closed, reserved synthetic destination represents the second device,
	// which has no installer tunnel listening on its own loopback interface.
	absent := loopbackTestListener(t)
	absentAddress := absent.Addr().String()
	_ = absent.Close()
	device := func(destination string) *http.Client {
		transport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != host {
				t.Errorf("unexpected endpoint: %s", address)
			}
			return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, destination)
		}}
		t.Cleanup(transport.CloseIdleConnections)
		return &http.Client{Transport: transport, Timeout: 2 * time.Second}
	}
	url := installer.URL + "/auth/local"
	original, second := device(host), device(absentAddress)
	response, err := original.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("original installer path: %d", response.StatusCode)
	}
	if response, err := second.Get(url); err == nil {
		response.Body.Close()
		t.Fatal("the original loopback address unexpectedly reached management from the other device")
	}
	installer.Close()
	if response, err := original.Get(url); err == nil {
		response.Body.Close()
		t.Fatal("closing the installer did not remove its management path")
	}
	if _, err := c.recoveryVerifier(); err != nil {
		t.Fatal("closing the installer lost independent recovery state")
	}
}
