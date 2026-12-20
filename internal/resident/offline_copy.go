package resident

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"path/filepath"

	"oikela/internal/backup"
)

// Bound memory while a slow browser saves its verified tool snapshot.
var offlineCopySlot = make(chan struct{}, 1)

func (p *providerControl) saveOfflineCopy(w http.ResponseWriter, guide, receipt []byte) {
	select {
	case offlineCopySlot <- struct{}{}:
		defer func() { <-offlineCopySlot }()
	default:
		w.Header().Del("Content-Disposition")
		http.Error(w, "Another recovery download is in progress. Try again when it finishes.", http.StatusServiceUnavailable)
		return
	}
	tool, err := backup.CachedTool(filepath.Join(p.dir, "tools"))
	if err != nil {
		w.Header().Set("Content-Disposition", `attachment; filename="Oikela-guide-only.txt"`)
		fmt.Fprintln(w, "Backup tool unavailable. This file contains only your guide and receipt. Keep any earlier tool copy. Try saving the ZIP again after a successful backup check.")
		_, _ = w.Write(guide)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="Oikela-recovery-copy.zip"`)
	if err := writeOfflineCopy(w, guide, receipt, tool); err != nil {
		// Headers may already be on the wire. Do not finish a truncated ZIP.
		panic(http.ErrAbortHandler)
	}
}

func writeOfflineCopy(w io.Writer, guide, receipt, tool []byte) error {
	z := zip.NewWriter(w)
	for _, entry := range []struct {
		name string
		data []byte
	}{
		{"Read me first.txt", guide},
		{"oikela-recovery-receipt.json", receipt},
		{"tools/Kopia-LICENSE.txt", []byte(backup.KopiaLicense)},
		{"tools/kopia-" + backup.Version, tool},
	} {
		h := zip.FileHeader{Name: entry.name, Method: zip.Store}
		h.SetMode(0600)
		if entry.name == "tools/kopia-"+backup.Version {
			h.SetMode(0700)
		}
		file, err := z.CreateHeader(&h)
		if err != nil {
			return err
		}
		if _, err = file.Write(entry.data); err != nil {
			return err
		}
	}
	return z.Close()
}
