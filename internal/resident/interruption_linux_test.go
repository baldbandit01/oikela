package resident

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Interrupt a file copy, a verification header read or the final tar block.
type interruptedArchive struct {
	*bytes.Reader
	pass, interruptPass int
	lastBlock           bool
	interrupt           func()
}

func (r *interruptedArchive) Seek(offset int64, whence int) (int64, error) {
	if whence == io.SeekStart && offset == 0 {
		r.pass++
	}
	return r.Reader.Seek(offset, whence)
}

func (r *interruptedArchive) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	trigger := n >= 4096
	if r.pass == 2 {
		trigger = n == 512
	}
	if r.lastBlock {
		trigger = r.Len() == 0
	}
	if r.pass == r.interruptPass && r.interrupt != nil && trigger {
		r.interrupt()
		r.interrupt = nil
	}
	return n, err
}

func TestReplacementInterruptedPublication(t *testing.T) {
	verifier, err := prepareRecoveryVerifier("independent synthetic recovery password")
	if err != nil {
		t.Fatal(err)
	}
	const path = "guest/library/large.jpg"
	payload := strings.Repeat("x", 256<<10)
	data := fixtureProfileArchive(t, "abcdef0123456789abcdef01", verifier, "", string(coreWithPhotosArchive)+"\n", false, map[string]string{path: payload})
	for _, tc := range []struct {
		name string
		pass int
		last bool
	}{
		{"extraction", 1, false}, {"verification", 2, false}, {"before publication", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			// Model the failed system, an unrelated volume and a clean system
			// as siblings. Only the clean directory is a recovery target.
			for _, volume := range []string{"old-system", "unrelated", "clean"} {
				if err := os.Mkdir(filepath.Join(root, volume), 0700); err != nil {
					t.Fatal(err)
				}
			}
			originals := map[string]string{"old-system/newer.jpg": "newer original outside the capture", "unrelated/notes": "unrelated household data"}
			for file, body := range originals {
				if err := os.WriteFile(filepath.Join(root, file), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			preserved := func() {
				t.Helper()
				for file, body := range originals {
					got, err := os.ReadFile(filepath.Join(root, file))
					if err != nil || string(got) != body {
						t.Fatal("surviving file changed", file)
					}
				}
			}
			dest := filepath.Join(root, "clean", "review")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			src := &interruptedArchive{Reader: bytes.NewReader(data), interruptPass: tc.pass, lastBlock: tc.last, interrupt: cancel}
			err := publishRecovery(ctx, src, t.TempDir(), dest)
			preserved()
			if src.interrupt != nil {
				t.Fatal("interruption point not exercised")
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}
			if !tc.last && src.Len() == 0 {
				t.Fatal("consumed remaining data after interruption")
			}
			if _, err := os.Lstat(dest); !os.IsNotExist(err) {
				t.Fatal("published interrupted output")
			}
			if err := publishRecovery(t.Context(), bytes.NewReader(data), t.TempDir(), dest); err != nil {
				t.Fatal(err)
			}
			preserved()
			if _, err := os.Stat(filepath.Join(dest, "guest/library/newer.jpg")); !os.IsNotExist(err) {
				t.Fatal("newer file incorrectly attributed to the archive")
			}
			got, err := os.ReadFile(filepath.Join(dest, path))
			if err != nil || string(got) != payload {
				t.Fatal("retry lost original")
			}
			if err := publishRecovery(t.Context(), bytes.NewReader(data), t.TempDir(), dest); !errors.Is(err, os.ErrExist) {
				t.Fatalf("repeat publication: %v", err)
			}
		})
	}
}

var _ io.ReadSeeker = (*interruptedArchive)(nil)
