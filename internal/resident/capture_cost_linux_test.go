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
	objects := func() int64 {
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
		before, up, down := objects(), counts.up.Load(), counts.down.Load()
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
		t.Logf("%s source=%d verified_tar=%d sent=%d received=%d object_growth=%d elapsed=%s", label, source, readback, counts.up.Load()-up, counts.down.Load()-down, objects()-before, time.Since(start))
	}
}
