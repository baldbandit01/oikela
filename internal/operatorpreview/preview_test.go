package operatorpreview

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestScenarioEvidence(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	all := scenarios(now)
	want := []string{"Controller connected", "Needs attention", "Needs attention", "Installation interrupted", "Setup incomplete"}
	for i, s := range all {
		t.Run(s.ID, func(t *testing.T) {
			v := inspect(s, now)
			if v.Status != want[i] || v.Verified != (i == 0) {
				t.Fatalf("unexpected evidence status: %+v", v)
			}
			if v.Steps[3].Status != "Not protected" {
				t.Fatal("unverified protection promoted")
			}
		})
	}
	ready := all[0]
	ready.Snapshot.IDs = []int{123}
	if inspect(ready, now).Verified {
		t.Fatal("wrong controller verified")
	}
	ready.Snapshot.IDs = []int{9902}
	ready.CheckedAt = now.Add(time.Hour)
	if inspect(ready, now).Verified {
		t.Fatal("future evidence verified")
	}
	ready.CheckedAt = now.Add(-25 * time.Hour)
	if inspect(ready, now).Verified {
		t.Fatal("stale evidence verified")
	}
}

func TestPreviewHTTP(t *testing.T) {
	h := handler("../../brand/dist", time.Now)
	for _, tc := range []struct {
		method, path, host string
		status             int
		body               string
	}{
		{"GET", "/", "localhost:8098", 200, "Welcome to your digital home"},
		{"GET", "/?scenario=interrupted", "localhost:8098", 200, "Review the interrupted installation"},
		{"GET", "/?scenario=unavailable&retry=1", "localhost:8098", 200, "Example check completed successfully"},
		{"GET", "/?scenario=interrupted&retry=1", "localhost:8098", 200, "Review the interrupted installation"},
		{"GET", "/?scenario=unknown", "localhost:8098", 404, "404"},
		{"GET", "/brand/css/tokens.css", "localhost:8098", 200, "--oikela-page"},
		{"GET", "/brand/README.md", "localhost:8098", 404, "404"},
		{"POST", "/", "localhost:8098", 405, "Method not allowed"},
		{"GET", "/", "example.invalid:8098", 403, "Local preview only"},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.body) {
			t.Errorf("%s %s got %d", tc.method, tc.path, w.Code)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
			t.Error("missing restrictive CSP")
		}
	}
}
