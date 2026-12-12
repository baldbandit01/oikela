//go:build linux

package main

import (
	"archive/tar"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefreshUnclaimedController(t *testing.T) {
	for _, mode := range []string{"update", "claimed-update", "unclaimed-as-claimed", "claimed", "without-opt-in", "failed-health"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			bin := filepath.Join(home, "bin")
			base := filepath.Join(home, ".local/share/oikela/controller")
			state := filepath.Join(base, "state")
			write := func(path, value string, perm os.FileMode) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(value), perm); err != nil {
					t.Fatal(err)
				}
			}
			old := "#!/bin/sh\nprintf 'old\\n'\n"
			health := "exit 0"
			if mode == "failed-health" {
				health = "exit 1"
			}
			newBinary := "#!/bin/sh\ncase \"$*\" in *refresh-http-*) " + health + ";; *refresh-idle) exit 0;; esac\nprintf 'new\\n'\n"
			write(filepath.Join(base, "oikela"), old, 0755)
			write(filepath.Join(state, "keep"), "preserve me", 0600)
			if mode == "claimed" || mode == "claimed-update" {
				write(filepath.Join(state, "recovery.sha256"), "approved", 0600)
			}
			unit := "[Unit]\nDescription=Oikela controller\n\n[Service]\nExecStart=" + base +
				"/oikela resident --state " + state + " --brand " + base + "/brand --port 18794 serve\n" +
				"Restart=on-failure\nNoNewPrivileges=yes\n\n[Install]\nWantedBy=default.target\n"
			write(filepath.Join(home, ".config/systemd/user/oikela-controller.service"), unit, 0600)
			write(filepath.Join(bin, "loginctl"), "#!/bin/sh\necho yes\n", 0755)
			write(filepath.Join(bin, "systemctl"), "#!/bin/sh\nexit 0\n", 0755)
			var bundle bytes.Buffer
			archive := tar.NewWriter(&bundle)
			if err := archive.WriteHeader(&tar.Header{Name: "oikela", Mode: 0755, Size: int64(len(newBinary))}); err != nil {
				t.Fatal(err)
			}
			if _, err := archive.Write([]byte(newBinary)); err != nil {
				t.Fatal(err)
			}
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
			action := "refresh-unclaimed"
			if mode == "claimed-update" || mode == "unclaimed-as-claimed" {
				action = "refresh-claimed"
			}
			if mode == "without-opt-in" {
				action = ""
			}
			cmd := exec.Command("sh", "-c", installResidentGuest, "oikela", "", action)
			cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"))
			cmd.Stdin = &bundle
			output, err := cmd.CombinedOutput()
			want := old
			if mode == "update" || mode == "claimed-update" {
				want = newBinary
				if err != nil || !strings.Contains(string(output), "Updated the ") || !strings.HasSuffix(string(output), "new\n") {
					t.Fatalf("refresh failed: %v: %s", err, output)
				}
			} else if err == nil {
				t.Fatalf("refresh should have stopped: %s", output)
			}
			if got, err := os.ReadFile(filepath.Join(base, "oikela")); err != nil || string(got) != want {
				t.Fatalf("unexpected installed binary after %s: %v", mode, err)
			}
			if mode == "claimed-update" {
				if got, err := os.ReadFile(filepath.Join(state, "recovery.sha256")); err != nil || string(got) != "approved" {
					t.Fatal("refresh changed the administrator recovery verifier")
				}
			}
			if got, err := os.ReadFile(filepath.Join(state, "keep")); err != nil || string(got) != "preserve me" {
				t.Fatal("refresh changed existing state")
			}
		})
	}
}
