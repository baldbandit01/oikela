// Package catalogexperiment compares candidate manifest declarations. It is
// deliberately test-only: no product parser, wire format, or app runner is
// established by these fixtures.
package catalogexperiment

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type manifest struct {
	Format             string    `json:"format"`
	ID                 string    `json:"id"`
	Capability         string    `json:"capability"`
	Category           string    `json:"category"`
	Name               string    `json:"name"`
	Upstream           string    `json:"upstream"`
	Documentation      string    `json:"documentation"`
	License            string    `json:"license"`
	Support            string    `json:"support"`
	ApplicationVersion string    `json:"application_version"`
	IntegrationVersion string    `json:"integration_version"`
	APIVersion         string    `json:"api_version"`
	Deployment         string    `json:"deployment"`
	Platforms          []string  `json:"platforms"`
	Permissions        []string  `json:"permissions"`
	Operations         []string  `json:"operations"`
	Volumes            []volume  `json:"volumes"`
	Database           *database `json:"database"`
	Trust              trust     `json:"trust"`
}

type volume struct {
	Purpose     string `json:"purpose"`
	MinimumGiB  int    `json:"minimum_gib"`
	Performance string `json:"performance"`
	Persistence string `json:"persistence"`
}

type database struct {
	Engine     string   `json:"engine"`
	Version    string   `json:"version"`
	Extensions []string `json:"extensions"`
}

type trust struct {
	OperatorCanRead bool   `json:"operator_can_read"`
	KeyCustody      string `json:"key_custody"`
	Limit           string `json:"limit"`
}

var candidateID = regexp.MustCompile(`^[a-z][a-z0-9-]{2,47}$`)
var version = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func parse(data []byte) (manifest, error) {
	var m manifest
	if len(data) > 16<<10 {
		return m, errors.New("candidate manifest is too large")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, fmt.Errorf("invalid candidate manifest: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return m, errors.New("candidate manifest has trailing data")
	}
	if m.Format != "experiment-1" || !candidateID.MatchString(m.ID) ||
		!candidateID.MatchString(m.Capability) || !candidateID.MatchString(m.Category) ||
		m.Name == "" || m.Upstream == "" || !strings.HasPrefix(m.Documentation, "https://") ||
		m.License == "" || m.Support == "" || m.Deployment != "compose" ||
		!version.MatchString(m.ApplicationVersion) || !version.MatchString(m.IntegrationVersion) ||
		m.APIVersion != "candidate-1" || len(m.Platforms) == 0 || len(m.Operations) == 0 ||
		len(m.Permissions) == 0 || len(m.Volumes) == 0 || m.Trust.KeyCustody == "" || m.Trust.Limit == "" {
		return m, errors.New("candidate manifest lacks a required, supported declaration")
	}
	for _, platform := range m.Platforms {
		if platform != "linux/amd64" {
			return m, errors.New("candidate platform is unsupported")
		}
	}
	for _, operation := range m.Operations {
		if !slices.Contains([]string{"install", "health", "capture", "restore", "export", "remove-data-retained"}, operation) {
			return m, errors.New("candidate lifecycle operation is unsupported")
		}
	}
	for _, permission := range m.Permissions {
		if !slices.Contains([]string{"workload:manage", "identity:client", "storage:allocate", "backup:capture"}, permission) {
			return m, errors.New("candidate permission is unsupported")
		}
	}
	seen := map[string]bool{}
	for _, v := range m.Volumes {
		if !slices.Contains([]string{"originals", "database", "cache", "documents"}, v.Purpose) || seen[v.Purpose] ||
			v.MinimumGiB < 1 || !slices.Contains([]string{"capacity", "low-latency"}, v.Performance) ||
			!slices.Contains([]string{"durable", "regenerable"}, v.Persistence) {
			return m, errors.New("candidate volume declaration is unsupported")
		}
		seen[v.Purpose] = true
	}
	if (m.Database == nil) == seen["database"] {
		return m, errors.New("database declaration and volume disagree")
	}
	if m.Database != nil && (m.Database.Engine == "" || m.Database.Version == "") {
		return m, errors.New("database compatibility is unspecified")
	}
	return m, nil
}

type placement struct {
	Platform     string
	AvailableGiB int
	Permissions  []string
}

// review models a pure pre-change refusal. It neither allocates nor runs a
// manifest, and does not imply that a real host can enforce this placement.
func review(m manifest, target placement) error {
	if !slices.Contains(m.Platforms, target.Platform) {
		return errors.New("this platform cannot run the candidate")
	}
	remaining := target.AvailableGiB
	if remaining < 0 {
		return errors.New("available space is unknown")
	}
	for _, volume := range m.Volumes {
		if volume.MinimumGiB < 1 || volume.MinimumGiB > remaining {
			return errors.New("the candidate needs more available space")
		}
		remaining -= volume.MinimumGiB
	}
	for _, permission := range m.Permissions {
		if !slices.Contains(target.Permissions, permission) {
			return errors.New("the candidate needs an unapproved permission")
		}
	}
	return nil
}

func fixture(t *testing.T, name string) ([]byte, manifest) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return data, m
}

func TestCandidateExamplesAndPrechangeRefusal(t *testing.T) {
	_, photos := fixture(t, "immich")
	_, notes := fixture(t, "synthetic-notes")
	if photos.Database == nil || notes.Database != nil || photos.Capability != "photos" || notes.Capability != "notes" {
		t.Fatal("the two candidate examples do not contrast database and file-only needs")
	}
	for _, m := range []manifest{photos, notes} {
		t.Run(m.ID, func(t *testing.T) {
			ready := placement{Platform: "linux/amd64", AvailableGiB: 100, Permissions: m.Permissions}
			if err := review(m, ready); err != nil {
				t.Fatal(err)
			}
			for _, bad := range []placement{
				{Platform: "linux/arm64", AvailableGiB: 100, Permissions: m.Permissions},
				{Platform: "linux/amd64", AvailableGiB: 0, Permissions: m.Permissions},
				{Platform: "linux/amd64", AvailableGiB: 100},
			} {
				if review(m, bad) == nil {
					t.Fatal("unsupported placement or permission was accepted")
				}
			}
		})
	}
	for _, tc := range []struct {
		space int
		allow bool
	}{{31, false}, {32, true}} {
		err := review(photos, placement{Platform: "linux/amd64", AvailableGiB: tc.space, Permissions: photos.Permissions})
		if (err == nil) != tc.allow {
			t.Fatalf("Photos at %d GiB: unexpected placement result %v", tc.space, err)
		}
	}
	overflow := photos
	overflow.Volumes = slices.Clone(photos.Volumes)
	overflow.Volumes[0].MinimumGiB = int(^uint(0) >> 1)
	if review(overflow, placement{Platform: "linux/amd64", AvailableGiB: 0, Permissions: photos.Permissions}) == nil {
		t.Fatal("overflowing volume total bypassed capacity refusal")
	}
}

func TestCandidateParserRejectsUnknownAndIncompatibleInputs(t *testing.T) {
	data, _ := fixture(t, "immich")
	for _, change := range []struct{ old, new string }{
		{`"experiment-1"`, `"experiment-2"`},
		{`"candidate-1"`, `"candidate-2"`},
		{`"platforms": ["linux/amd64"]`, `"platforms": ["linux/arm64"]`},
		{`"deployment": "compose"`, `"deployment": "shell"`},
		{`"permissions": [`, `"command": "sudo anything", "permissions": [`},
		{`"trust": {`, `"trust": {"client_secret": "synthetic-private-marker",`},
		{`"purpose": "database"`, `"purpose": "documents"`},
		{`"persistence": "durable"`, `"persistence": "unknown"`},
	} {
		modified := bytes.Replace(data, []byte(change.old), []byte(change.new), 1)
		if bytes.Equal(modified, data) {
			t.Fatalf("fixture marker missing: %s", change.old)
		}
		if _, err := parse(modified); err == nil {
			t.Fatalf("unsafe candidate accepted after %s", change.old)
		}
	}
	if _, err := parse(append(data, []byte(`{"format":"experiment-1"}`)...)); err == nil {
		t.Fatal("trailing manifest was accepted")
	}
	for _, tc := range []struct {
		name  string
		value any
		omit  bool
	}{
		{"omitted permissions", nil, true},
		{"empty permissions", []string{}, false},
		{"unsupported permission", []string{"host:root"}, false},
		{"database omitted with volume retained", nil, false},
	} {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		field := "permissions"
		if tc.name == "database omitted with volume retained" {
			field = "database"
		}
		if tc.omit {
			delete(raw, field)
		} else {
			value, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			raw[field] = value
		}
		changed, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parse(changed); err == nil {
			t.Fatalf("%s was accepted", tc.name)
		}
	}
	validButLarge := append(slices.Clone(data), bytes.Repeat([]byte(" "), 16<<10)...)
	if !json.Valid(validButLarge) {
		t.Fatal("oversize fixture is not valid JSON")
	}
	if _, err := parse(validButLarge); err == nil {
		t.Fatal("oversized valid candidate was accepted")
	}
}
