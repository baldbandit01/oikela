package resident

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type portalTestTransport func(*http.Request) (*http.Response, error)

func (f portalTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCorePortalReadinessWaitsForActualEndpoint(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: portalTestTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://lab.oikela.test/_health" {
			t.Fatalf("unexpected readiness endpoint: %s", r.URL)
		}
		status := http.StatusServiceUnavailable
		if calls > 1 {
			status = http.StatusNoContent
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})}
	if err := waitForCorePortal(context.Background(), client, "lab.oikela.test"); err != nil || calls != 2 {
		t.Fatalf("normal proxy startup did not recover: calls %d, err %v", calls, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	client.Transport = portalTestTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})
	if err := waitForCorePortal(ctx, client, "lab.oikela.test"); err == nil {
		t.Fatal("unavailable portal was accepted")
	}
}
