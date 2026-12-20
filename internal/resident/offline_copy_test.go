package resident

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

const copyURL = "/home/protection/recovery-receipt?format=copy"

func TestOfflineCopyUnavailable(t *testing.T) {
	p, _ := syntheticHome(t, false)
	tools := filepath.Join(p.dir, "tools")
	if err := os.Mkdir(tools, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tools, "kopia-"+backup.Version)
	for _, kind := range []string{"missing", "damaged", "symlink"} {
		switch kind {
		case "damaged":
			if err := os.WriteFile(path, []byte("private fixture"), 0700); err != nil {
				t.Fatal(err)
			}
		case "symlink":
			if err := os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(path+".old", path); err != nil {
				t.Fatal(err)
			}
		}
		w := httptest.NewRecorder()
		p.serveRecoveryReceipt(w, httptest.NewRequest("GET", copyURL, nil))
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "guide-only.txt") || !strings.Contains(w.Body.String(), "someone you removed") || !strings.Contains(w.Body.String(), "Backup tool unavailable") || !strings.Contains(w.Body.String(), "Recovery receipt (JSON)") || strings.Contains(w.Body.String(), "private fixture") {
			t.Fatalf("%s tool did not fall back to a safe guide", kind)
		}
	}
	offlineCopySlot <- struct{}{}
	defer func() { <-offlineCopySlot }()
	w := httptest.NewRecorder()
	p.serveRecoveryReceipt(w, httptest.NewRequest("GET", copyURL, nil))
	if w.Code != 503 || w.Header().Get("Content-Disposition") != "" {
		t.Fatal("concurrent copy not refused")
	}
}

// Extract only the expected members in a fresh directory, then let the
// normal recovery path check the executable and consume this receipt.
func retainedRecoveryCopy(t *testing.T, dir string, point backup.Receipt) (string, backup.Receipt) {
	t.Helper()
	p, _ := syntheticHome(t, true)
	p.dir = dir
	p.state.HomePreparation.Plan.CoreOnly = false
	p.state.HomeProtection = &householdProtection{Status: "interrupted", VerifiedAt: time.Now(), Receipt: point, Detail: "private fixture", VerifiedProfile: coreWithPhotosArchive}
	w := httptest.NewRecorder()
	url := copyURL + "&point=" + p.state.receiptSelection(p.state.selectedProtection())
	p.serveRecoveryReceipt(w, httptest.NewRequest("GET", url, nil))
	return extractRecoveryCopy(t, w, point, true)
}

func extractRecoveryCopy(t *testing.T, w *httptest.ResponseRecorder, point backup.Receipt, interrupted bool) (string, backup.Receipt) {
	t.Helper()
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/zip" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("expected a private ZIP download")
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 4 {
		t.Fatal("unexpected contents")
	}
	tool := "kopia-" + backup.Version
	cache := t.TempDir()
	var guide, receipt, license []byte
	for _, entry := range z.File {
		r, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		switch entry.Name {
		case "Read me first.txt":
			guide, err = io.ReadAll(r)
		case "oikela-recovery-receipt.json":
			receipt, err = io.ReadAll(r)
		case "tools/Kopia-LICENSE.txt":
			license, err = io.ReadAll(r)
		case "tools/" + tool:
			if entry.Mode().Perm() != 0700 {
				t.Fatal("unexpected executable permissions")
			}
			dst, e := os.OpenFile(filepath.Join(cache, tool), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
			if e != nil {
				t.Fatal(e)
			}
			_, err = io.Copy(dst, r)
			if e = dst.Close(); e != nil {
				t.Fatal(e)
			}
		default:
			t.Fatal("unexpected file")
		}
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Contains(guide, []byte("someone you removed")) || !bytes.Contains(guide, []byte("shared albums")) {
		t.Fatal("missing access guidance in the saved ZIP")
	}
	var recovered backup.Receipt
	if json.Unmarshal(receipt, &recovered) != nil || recovered != point || !bytes.HasSuffix(guide, receipt) || bytes.Contains(guide, []byte("private fixture")) || bytes.Contains(guide, []byte("unfinished")) != interrupted || !bytes.Contains(guide, []byte("Photos library were included")) || !bytes.Contains(guide, []byte(tool)) || !bytes.Contains(license, []byte("Apache License")) {
		t.Fatal("missing or incorrect retained records")
	}
	if _, err := backup.CachedTool(cache); err != nil {
		t.Fatal(err)
	}
	if !interrupted {
		return cache, recovered
	}
	// One changed byte at the same size must not pass the download check.
	path := filepath.Join(cache, tool)
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var first [1]byte
	if _, err = f.ReadAt(first[:], 0); err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte{first[0] ^ 1}, 0); err != nil {
		t.Fatal(err)
	}
	if data, err := backup.CachedTool(cache); err == nil || data != nil {
		t.Fatal("corrupt executable exported")
	}
	if _, err = f.WriteAt(first[:], 0); err != nil {
		t.Fatal(err)
	}
	return cache, recovered
}

type interruptedCopy struct{ bytes.Buffer }

func (w *interruptedCopy) Write(b []byte) (int, error) {
	if len(b) > 64 {
		b = b[:64]
	}
	n, _ := w.Buffer.Write(b)
	return n, io.ErrClosedPipe
}

func TestOfflineCopyInterrupted(t *testing.T) {
	var w interruptedCopy
	if err := writeOfflineCopy(&w, []byte("guide"), []byte("{}"), make([]byte, 8192)); err == nil {
		t.Fatal("missed interruption")
	}
	if _, err := zip.NewReader(bytes.NewReader(w.Bytes()), int64(w.Len())); err == nil {
		t.Fatal("partial copy opened as a complete ZIP")
	}
}
