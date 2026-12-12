package resident

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type notifyingProgressRecorder struct {
	*httptest.ResponseRecorder
	flushed chan struct{}
}

func (w notifyingProgressRecorder) Flush() {
	w.ResponseRecorder.Flush()
	select {
	case w.flushed <- struct{}{}:
	default:
	}
}

func TestWorkloadProgressStreamsThroughCompletion(t *testing.T) {
	p := &providerControl{state: providerState{Job: &providerJob{Status: "running", Phase: "starting"}}}
	w := notifyingProgressRecorder{httptest.NewRecorder(), make(chan struct{}, 1)}
	r := httptest.NewRequest("GET", "/proxmox/events", nil)
	go func() {
		<-w.flushed
		p.mu.Lock()
		p.state.Job.Status = "ready"
		p.state.Job.Phase = "verifying-guest"
		p.mu.Unlock()
	}()
	p.streamWorkload(w, r, func() bool { return true })
	body := w.Body.String()
	if !strings.Contains(body, `data: {"Status":"running","Phase":"starting"}`) ||
		!strings.Contains(body, `data: {"Status":"ready","Phase":"verifying-guest"}`) {
		t.Fatalf("stream omitted a transition: %s", body)
	}
}

func TestRevokedSessionCannotReadWorkloadProgress(t *testing.T) {
	p := &providerControl{state: providerState{Job: &providerJob{Status: "running", Updated: time.Now()}}}
	w := httptest.NewRecorder()
	p.streamWorkload(w, httptest.NewRequest("GET", "/proxmox/events", nil), func() bool { return false })
	if w.Body.Len() != 0 {
		t.Fatal("unauthorized stream emitted progress")
	}
}
