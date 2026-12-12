// Package operatorpreview implements the isolated, read-only first-operator experiment.
package operatorpreview

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"oikela/internal/proxmox"
)

//go:embed page.html preview.css
var files embed.FS

var page = template.Must(template.ParseFS(files, "page.html"))

const freshFor = 24 * time.Hour // demonstration policy, not a production SLA

type scenario struct {
	ID, Label, Description string
	Enrolled, Interrupted  bool
	Snapshot               *proxmox.Snapshot
	CheckedAt              time.Time
}

type view struct {
	Scenarios                                                                                []scenario
	Selected                                                                                 scenario
	Title, Intro, Status, Tone, Verification, Checked, Detail, Action, NextTitle, NextDetail string
	Verified, CanRetry, Retried                                                              bool
	Steps                                                                                    []step
}

type step struct{ Title, Detail, Status, Tone string }

func scenarios(now time.Time) []scenario {
	snapshot := &proxmox.Snapshot{Schema: 1, Node: "example-pve", Online: true, IDs: []int{9902}, Memory: 32768, Storage: map[string]proxmox.Storage{"local-zfs": {Available: true, Content: []string{"images"}, GiB: 200}}}
	offline := *snapshot
	offline.Online = false
	offline.IDs = nil
	return []scenario{
		{ID: "ready", Label: "Controller connected", Description: "A completed enrollment and recent inspection.", Enrolled: true, Snapshot: snapshot, CheckedAt: now.Add(-8 * time.Minute)},
		{ID: "stale", Label: "Verification out of date", Description: "The last successful inspection is older than the preview freshness window.", Enrolled: true, Snapshot: snapshot, CheckedAt: now.Add(-48 * time.Hour)},
		{ID: "unavailable", Label: "Connection unavailable", Description: "A recent inspection could not confirm the expected controller.", Enrolled: true, Snapshot: &offline, CheckedAt: now.Add(-4 * time.Minute)},
		{ID: "interrupted", Label: "Installation interrupted", Description: "Enrollment stopped before completion was confirmed.", Interrupted: true},
		{ID: "incomplete", Label: "Setup not completed", Description: "No confirmed enrollment or inspection is available."},
	}
}

func inspect(s scenario, now time.Time) view {
	v := view{Selected: s, Tone: "attention", Status: "Needs attention", Checked: "No successful check recorded", Verification: "Not verified", Detail: "No current inspection evidence is available.", Action: "Review setup", NextTitle: "Finish setting up your controller", NextDetail: "Complete the installer and confirm its result before adding services."}
	switch {
	case s.Interrupted:
		v.Title = "Let's finish setting up your home."
		v.Intro = "Installation stopped before we could confirm your controller was ready. Your setup may be partially complete."
		v.Status = "Installation interrupted"
		v.NextTitle = "Review the interrupted installation"
		v.NextDetail = "Keep your installer record. Check the existing controller and installation evidence before attempting setup again."
	case !s.Enrolled:
		v.Title = "Your home is taking shape."
		v.Intro = "Your controller setup has not been confirmed. Finish this step before connecting your digital life."
		v.Status = "Setup incomplete"
	case s.Snapshot == nil || s.Snapshot.Schema != 1 || !s.Snapshot.Online || s.Snapshot.Node != "example-pve" || !slices.Contains(s.Snapshot.IDs, 9902):
		v.Title = "We couldn't verify your connection."
		v.Intro = "Your controller was enrolled, but the latest check could not confirm its connection."
		v.Verification = "Connection not confirmed"
		v.Detail = "The expected controller wasn't confirmed by the latest provider inspection."
		v.NextTitle = "Check your controller connection"
		v.NextDetail = "Review the controller's connection and repeat the read-only inspection when it is available."
		v.Action = "View connection details"
		v.CanRetry = true
	case s.CheckedAt.IsZero() || s.CheckedAt.After(now) || now.Sub(s.CheckedAt) > freshFor:
		v.Title = "Your connection needs a fresh check."
		v.Intro = "Your controller was connected at the last successful check. We don't have recent evidence that it is still reachable."
		v.Verification = "Last check out of date"
		v.Detail = "The previous inspection confirmed the controller, but it is outside the preview's 24-hour freshness window."
		v.NextTitle = "Refresh connection verification"
		v.NextDetail = "Run a new read-only inspection before relying on the current connection."
		v.Action = "View connection details"
		v.CanRetry = true
	default:
		v.Title = "Welcome to your digital home."
		v.Intro = "Your controller is set up and its connection has been verified. You're ready to take the next step toward making your digital life yours."
		v.Status = "Controller connected"
		v.Tone = "success"
		v.Verification = "Connection verified"
		v.Detail = "The provider inspection found the expected controller on an available host."
		v.Verified = true
		v.NextTitle = "Start with your photos"
		v.NextDetail = "Your next milestone is preparing Photos, including storage and backup protection. This capability is still in development."
		v.Action = "Explore Photos"
	}
	if !s.CheckedAt.IsZero() {
		v.Checked = s.CheckedAt.Format("Jan 2, 2006 · 15:04 MST")
	}
	controller := step{Title: "Your controller", Detail: "Installation and enrollment have not been confirmed.", Status: "Incomplete", Tone: "attention"}
	if s.Interrupted {
		controller.Status = "Interrupted"
		controller.Detail = "Review the saved installation evidence before retrying."
	}
	if s.Enrolled {
		controller = step{Title: "Your controller", Detail: "Installation and enrollment completed in this example.", Status: "Established", Tone: "success"}
	}
	connection := step{Title: "Connection", Detail: v.Detail, Status: v.Verification, Tone: "attention"}
	if v.Verified {
		connection.Tone = "success"
	}
	v.Steps = []step{controller, connection, {Title: "Your domain", Detail: "A stable address for your household has not been configured.", Status: "Not configured", Tone: "neutral"}, {Title: "Backup & recovery", Detail: "No verified backup destination or restore evidence is available.", Status: "Not protected", Tone: "attention"}}
	return v
}

func handler(brandDir string, now func() time.Time) http.Handler {
	started := now()
	mux := http.NewServeMux()
	assets := map[string]string{
		"/brand/css/tokens.css": "css/tokens.css", "/brand/fonts/outfit.woff2": "fonts/outfit.woff2", "/brand/fonts/dm-sans.woff2": "fonts/dm-sans.woff2",
		"/brand/logos/horizontal-color.svg": "logos/horizontal-color.svg", "/brand/logos/horizontal-dark.svg": "logos/horizontal-dark.svg", "/brand/icons/photos.svg": "icons/photos.svg",
	}
	for route, name := range assets {
		path := filepath.Join(brandDir, name)
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, path) })
	}
	mux.HandleFunc("/preview.css", func(w http.ResponseWriter, r *http.Request) {
		data, _ := files.ReadFile("preview.css")
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Write(data)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		all := scenarios(started)
		id := r.URL.Query().Get("scenario")
		if id == "" {
			id = "ready"
		}
		for _, s := range all {
			if s.ID == id {
				v := inspect(s, now())
				if r.URL.Query().Get("retry") == "1" && v.CanRetry {
					s.Snapshot = all[0].Snapshot
					s.CheckedAt = now()
					v = inspect(s, now())
					v.Retried = true
				}
				v.Scenarios = all
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if err := page.Execute(w, v); err != nil {
					return
				}
				return
			}
		}
		http.NotFound(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "127.0.0.1" && host != "localhost") {
			http.Error(w, "Local preview only", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// Serve starts a loopback-only synthetic preview. No provider calls or state mutations occur.
func Serve(ctx context.Context, port int, brandDir string) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid preview port")
	}
	if _, err := os.Stat(filepath.Join(brandDir, "css", "tokens.css")); err != nil {
		return fmt.Errorf("approved brand assets: %w", err)
	}
	ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	server := &http.Server{Handler: handler(brandDir, time.Now), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	fmt.Printf("Oikela experimental operator preview: http://%s/\n", ln.Addr())
	err = server.Serve(ln)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Styles returns the approved preview stylesheet for the experimental resident UI.
func Styles() []byte {
	data, _ := files.ReadFile("preview.css")
	return data
}
