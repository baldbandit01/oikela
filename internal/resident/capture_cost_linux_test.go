package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"oikela/internal/backup"
)

// Count encrypted bytes on the disposable loopback connection. Both
// endpoints belong to this test. Never terminate TLS or retain traffic.
type wireCount struct{ up, down trafficBytes }
type trafficBytes struct{ atomic.Int64 }

func (n *trafficBytes) Write(b []byte) (int, error) { n.Add(int64(len(b))); return len(b), nil }

func countTestTraffic(t *testing.T, b *backup.Binding) *wireCount {
	endpoint, err := net.ResolveTCPAddr("tcp4", strings.TrimPrefix(b.URL, "https://"))
	if err != nil || !endpoint.IP.IsLoopback() {
		t.Fatal("expected local test repository")
	}
	listener := loopbackTestListener(t)
	b.URL = "https://" + listener.Addr().String()
	var wg sync.WaitGroup
	counts := new(wireCount)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				server, err := net.DialTCP("tcp4", nil, endpoint)
				if err != nil {
					return
				}
				defer server.Close()
				finished := make(chan struct{})
				go func() {
					io.Copy(io.MultiWriter(server, &counts.up), conn)
					server.CloseWrite()
					close(finished)
				}()
				io.Copy(io.MultiWriter(conn, &counts.down), server)
				conn.Close()
				<-finished
			}()
		}
	}()
	t.Cleanup(func() { listener.Close(); wg.Wait() })
	return counts
}

func TestCaptureTransferCost(t *testing.T) {
	if os.Getenv("OIKELA_TEST_CAPTURE_COST") != "1" {
		t.Skip("opt-in 128 MiB repository comparison")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	root := t.TempDir()
	var space unix.Statfs_t
	if err := unix.Statfs(root, &space); err != nil {
		t.Fatal(err)
	}
	if space.Frsize <= 0 || space.Bavail < (1<<30)/uint64(space.Frsize) {
		t.Skip("reserve at least 1 GiB for this synthetic comparison")
	}
	binary, binding, _, _ := disposableRepository(t, ctx, root)
	counts := countTestTraffic(t, &binding)
	// In-memory, fixed-order input separates producer bytes from socket
	// traffic. 512 small files and one larger payload, each group 64 MiB.
	rng := rand.New(rand.NewSource(96))
	media := make([]byte, 128<<20)
	rng.Read(media)
	const small = 128 << 10
	const series = "aaaaaaaaaaaaaaaaaaaaaaaa"
	dir := t.TempDir()
	for pass, label := range []string{"seed", "unchanged", "five-files", "one-percent-bytes", "rename", "delete", "fresh-client"} {
		switch label {
		case "five-files":
			for i := 0; i < 5; i++ {
				rng.Read(media[i*100*small : i*100*small+small])
			}
		case "one-percent-bytes":
			rng.Read(media[64<<20 : (64<<20)+len(media)/100])
		case "fresh-client":
			dir = t.TempDir()
		}
		client, err := backup.NewClient(binary, dir, binding)
		if err != nil {
			t.Fatal(err)
		}
		before, up, down := repositoryObjectBytes(t, root), counts.up.Load(), counts.down.Load()
		start := time.Now()
		var source, readback int64
		hash := sha256.New()
		_, err = client.Capture(ctx, fmt.Sprintf("%024x", pass+1), series, func(out io.Writer) error {
			w := tar.NewWriter(io.MultiWriter(out, hash))
			for i := 0; i <= 512; i++ {
				name := fmt.Sprintf("guest/library/%04d", i)
				if pass >= 4 {
					if i == 2 && pass >= 5 {
						continue
					}
					if i == 1 {
						name += "-renamed"
					}
				}
				data := media[i*small:]
				if i != 512 {
					data = data[:small]
				}
				source += int64(len(data))
				if err := writeCaptureEntry(w, name, data); err != nil {
					return err
				}
			}
			return w.Close()
		}, func(r io.Reader) error {
			check := sha256.New()
			var err error
			readback, err = io.Copy(check, r)
			if err != nil {
				return err
			}
			if !bytes.Equal(hash.Sum(nil), check.Sum(nil)) {
				return fmt.Errorf("readback mismatch")
			}
			return nil
		})
		client.Close()
		if err != nil {
			t.Fatal(err)
		}
		if source == 0 || readback < source {
			t.Fatal("missing producer or verification stream")
		}
		if counts.up.Load() <= up || counts.down.Load() <= down {
			t.Fatal("missing transfer counters")
		}
		t.Logf("%s source=%d verified_tar=%d sent=%d received=%d object_growth=%d elapsed=%s", label, source, readback, counts.up.Load()-up, counts.down.Load()-down, repositoryObjectBytes(t, root)-before, time.Since(start))
	}
}

func repositoryObjectBytes(t *testing.T, root string) int64 {
	t.Helper()
	var total int64
	err := filepath.WalkDir(filepath.Join(root, "repository", "objects"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return total
}

// TestDiskCaptureCost separates logical source reads from encrypted traffic.
// Every pass recovers the exact receipt into a fresh client cache. The OS
// and server stay warm. No application or production data participates.
func TestDiskCaptureCost(t *testing.T) {
	if os.Getenv("OIKELA_TEST_DISK_COST") != "1" {
		t.Skip("opt-in disk and fresh recovery measurement")
	}
	measureDiskCapture(t, false)
}

func TestFileCaptureCost(t *testing.T) {
	if os.Getenv("OIKELA_TEST_FILE_COST") != "1" {
		t.Skip("opt-in direct file comparison")
	}
	measureDiskCapture(t, true)
}

func measureDiskCapture(t *testing.T, files bool) {
	root := t.TempDir()
	var space unix.Statfs_t
	if err := unix.Statfs(root, &space); err != nil {
		t.Fatal(err)
	}
	if space.Frsize <= 0 || space.Bavail < (1536<<20)/uint64(space.Frsize) {
		t.Skip("reserve 1.5 GiB for this measurement")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	binary, binding, _, _ := disposableRepository(t, ctx, root)
	counts := countTestTraffic(t, &binding)
	writer := t.TempDir()
	client, err := backup.NewClient(binary, writer, binding)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	library := t.TempDir()
	const total = 140000000
	const small = 70000
	const large = total - 999*small
	rng := rand.New(rand.NewSource(960))
	path := func(i int) string { return filepath.Join(library, fmt.Sprintf("%04d", i)) }
	replace := func(i, n int) {
		t.Helper()
		buf := make([]byte, n)
		rng.Read(buf)
		if err := os.WriteFile(path(i), buf, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 999; i++ {
		replace(i, small)
	}
	replace(999, large)
	phases := []string{"seed", "unchanged", "one-percent-files", "one-percent-bytes", "rename", "delete"}
	if files {
		phases = append(phases, "same-time-default", "same-time-forced")
	} else {
		phases = append(phases, "same-time-tar")
	}
	for pass, label := range phases {
		var prior mediaManifest
		switch label {
		case "same-time-default", "same-time-tar":
			prior = diskManifest(t, library)
			info, err := os.Stat(path(3))
			if err != nil {
				t.Fatal(err)
			}
			replace(3, small)
			if err := os.Chtimes(path(3), info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			updated, err := os.Stat(path(3))
			if err != nil || updated.Size() != info.Size() || !updated.ModTime().Equal(info.ModTime()) {
				t.Fatal("could not reproduce equal metadata")
			}
		case "one-percent-files":
			for i := 0; i < 10; i++ {
				replace(100*i, small)
			}
		case "one-percent-bytes":
			f, err := os.OpenFile(path(999), os.O_WRONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, total/100)
			rng.Read(buf)
			_, writeErr := f.WriteAt(buf, large/2)
			if err := f.Close(); err != nil || writeErr != nil {
				t.Fatal("video edit failed")
			}
		case "rename":
			if err := os.Rename(path(1), path(1)+"-renamed"); err != nil {
				t.Fatal(err)
			}
		case "delete":
			if err := os.Remove(path(2)); err != nil {
				t.Fatal(err)
			}
		}
		// Each subtest releases its cold client's cache before the next edit.
		ok := t.Run(label, func(t *testing.T) {
			expected := diskManifest(t, library)
			if files {
				measureFileSnapshot(t, ctx, binary, binding, root, writer, library, label, counts, expected, prior)
				return
			}
			before := repositoryObjectBytes(t, root)
			up, down := counts.up.Load(), counts.down.Load()
			var source, verified int64
			var scan, reads time.Duration
			start := time.Now()
			receipt, err := client.Capture(ctx, fmt.Sprintf("%024x", pass+1), "bbbbbbbbbbbbbbbbbbbbbbbb", func(out io.Writer) error {
				now := time.Now()
				entries, err := os.ReadDir(library)
				if err != nil {
					return err
				}
				var planned int64
				for _, entry := range entries {
					info, err := entry.Info()
					if err != nil {
						return err
					}
					planned += info.Size()
				}
				scan = time.Since(now)
				w := tar.NewWriter(out)
				for _, entry := range entries {
					now = time.Now()
					data, err := os.ReadFile(filepath.Join(library, entry.Name()))
					reads += time.Since(now)
					if err != nil {
						return err
					}
					source += int64(len(data))
					if err := writeCaptureEntry(w, "guest/library/"+entry.Name(), data); err != nil {
						return err
					}
				}
				if source != planned {
					return fmt.Errorf("unexpected size change")
				}
				return w.Close()
			}, func(r io.Reader) error {
				var count trafficBytes
				input := io.TeeReader(r, &count)
				if err := checkTarManifest(input, expected); err != nil {
					return err
				}
				_, err := io.Copy(io.Discard, input)
				verified = count.Load()
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			elapsed := time.Since(start)
			want := int64(total)
			if label == "delete" || label == "same-time-tar" {
				want -= small
			}
			if source != want || verified <= source {
				t.Fatal("incomplete source or readback")
			}
			growth := repositoryObjectBytes(t, root) - before
			sent, received := counts.up.Load()-up, counts.down.Load()-down
			cold, err := backup.NewClient(binary, t.TempDir(), binding)
			if err != nil {
				t.Fatal(err)
			}
			defer cold.Close()
			digest := sha256.New()
			up, down = counts.up.Load(), counts.down.Load()
			start = time.Now()
			if err := cold.Retrieve(ctx, receipt.SnapshotID, digest); err != nil {
				t.Fatal(err)
			}
			recovery := time.Since(start)
			if fmt.Sprintf("%x", digest.Sum(nil)) != receipt.SHA256 {
				t.Fatal("fresh recovery mismatch")
			}
			t.Logf("source=%d scan=%s reads=%s verified=%d sent=%d received=%d growth=%d capture=%s fresh_sent=%d fresh_received=%d recovery=%s", source, scan, reads, verified, sent, received, growth, elapsed, counts.up.Load()-up, counts.down.Load()-down, recovery)
		})
		if !ok {
			return
		}
	}
}
