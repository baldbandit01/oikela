package resident

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type workloadProgress struct {
	Status, Phase string
}

func (p *providerControl) workloadProgress() workloadProgress {
	p.mu.Lock()
	defer p.mu.Unlock()
	if job := p.state.Job; job != nil {
		return workloadProgress{job.Status, job.Phase}
	}
	return workloadProgress{}
}

func (p *providerControl) streamWorkload(w http.ResponseWriter, r *http.Request, authorized func() bool) {
	w.Header().Set("Content-Type", "text/event-stream")
	controller := http.NewResponseController(w)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	reconnect := time.NewTimer(55 * time.Second)
	defer reconnect.Stop()
	var last workloadProgress
	for {
		if !authorized() {
			return
		}
		current := p.workloadProgress()
		if current != last {
			data, err := json.Marshal(current)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil || controller.Flush() != nil {
				return
			}
			last = current
		}
		if current.Status != "running" {
			return
		}
		select {
		case <-ticker.C:
		case <-reconnect.C:
			return
		case <-r.Context().Done():
			return
		}
	}
}
