package resident

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the actual engine's restart policy and Compose identity with a
// sleeping process. The fixture has no app, network or household files.
func TestPhotosRestartObservation(t *testing.T) {
	if os.Getenv("OIKELA_TEST_PHOTOS_RESTART") != "1" {
		t.Skip("opt in to the isolated Docker restart check")
	}
	dir := t.TempDir()
	id, err := secret()
	if err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH"), "DOCKER_HOST=unix:///var/run/docker.sock", "COMPOSE_PROJECT_NAME=oikela-policy-" + id[:16]}
	for name, data := range map[string]string{
		"operation":           "fixture",
		"compose.access.yaml": "services: {}\n",
		"compose.yaml": `services:
  immich-server:
    image: docker.io/postgres:17.11-alpine@sha256:e5d2edd28b1f8d40a0a6c0c9cdc545b19b56a0d5d88f94bc11a97d970d4700d0
    entrypoint: ["sleep", "600"]
    network_mode: none
    restart: always
    labels:
      fixture.keep: unchanged
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"library", "database"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	docker := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Dir, cmd.Env = dir, env
		data, err := cmd.Output()
		if err != nil {
			t.Fatalf("fixture Docker %s failed: %v", args[0], err)
		}
		return strings.TrimSpace(string(data))
	}
	t.Cleanup(func() { docker("compose", "down", "-v", "-t", "2") })
	docker("compose", "up", "--pull", "never", "-d", "--wait")
	server := docker("compose", "ps", "-a", "-q", "immich-server")
	if !photoServerID.MatchString(server) {
		t.Fatal("fixture container unavailable")
	}
	control := func(action, token string) []string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "bash", "-s")
		cmd.Dir = dir
		cmd.Env = append(env, "OIKELA_WORKLOAD=fixture", "action="+action, "expected="+server, "release="+token)
		cmd.Stdin = strings.NewReader(strings.Replace(photosOwnerScript, "cd /opt/oikela-household", "cd .", 1))
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("fixture %s failed: %v", action, err)
		}
		return strings.Fields(string(out))
	}
	check := func(status, policy, state string) string {
		t.Helper()
		fields := control("status", "")
		if len(fields) != 3 || fields[0] != server || fields[2] != status {
			t.Fatalf("expected %s", status)
		}
		got := docker("inspect", "-f", `{{.HostConfig.RestartPolicy.Name}} {{.State.Status}} {{.HostConfig.NetworkMode}} {{index .Config.Labels "fixture.keep"}}`, server)
		if got != policy+" "+state+" none unchanged" {
			t.Fatal("unexpected container change")
		}
		return fields[1]
	}
	check("available", "always", "running")
	for _, policy := range []string{"unless-stopped", "on-failure", "no"} {
		docker("update", "--restart="+policy, server)
		if check("restart-changed", policy, "running") != "none" {
			t.Fatal("inferred owner stop")
		}
	}
	control("stop", "")
	token := check("stopped", "no", "exited")
	if !photoStopID.MatchString(token) {
		t.Fatal("missing stop intent")
	}
	control("start", token)
	check("available", "always", "running")
}
