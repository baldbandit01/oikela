// Package distribution serves the exact source embedded at release construction.
package distribution

import "net/http"

var source []byte

func Available() bool { return len(source) != 0 }

// ServeSource is called behind the application's existing session and host checks.
func ServeSource(w http.ResponseWriter, r *http.Request) {
	if !Available() || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="oikela-source.tar.gz"`)
	_, _ = w.Write(source)
}
