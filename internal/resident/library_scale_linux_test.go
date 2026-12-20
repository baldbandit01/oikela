package resident

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oikela/internal/backup"
)

// Bounded synthetic materialization. Keep the large planning scenarios
// separate so a typo in a model cannot allocate a household-sized corpus.
type libraryLoad struct {
	files, people, editEvery, padding, databaseBytes int
	video                                            []byte
}

type libraryRecord struct {
	Path                  string
	Owner, Album, Related int
	Shared                bool
}

type inventory map[string][32]byte

func (want inventory) check(root string) error {
	seen := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		digest, ok := want[name]
		if !ok || !d.Type().IsRegular() {
			return fmt.Errorf("unexpected file %s", name)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if sha256.Sum256(b) != digest {
			return fmt.Errorf("changed file %s", name)
		}
		seen++
		return nil
	})
	if err != nil {
		return err
	}
	if seen != len(want) {
		return fmt.Errorf("recovered %d of %d files", seen, len(want))
	}
	return nil
}

func (l libraryLoad) build(t *testing.T, revision int) (map[string]string, inventory) {
	t.Helper()
	if l.files < 20 || l.files > 45000 || l.people < 2 || l.people > 20 || l.editEvery < 1 || l.padding < 0 || l.padding > 60000 || l.files*l.padding > 32<<20 || l.databaseBytes < 0 || l.databaseBytes > 16<<20 {
		t.Fatal("invalid smoke load")
	}
	jpegBytes := func(width, height int) []byte {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height)), nil); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	small := jpegBytes(16, 16)
	large := jpegBytes(4096, 3072)
	files := make(map[string]string, l.files)
	want := make(inventory, l.files)
	var catalog bytes.Buffer
	catalog.WriteString("PGDMP")
	enc := json.NewEncoder(&catalog)
	for n := 0; n < l.files; n++ {
		id := n
		if revision > 0 && n == 4 {
			id = l.files + revision
		} // replace a deleted item with an upload
		base := fmt.Sprintf("guest/library/%04d/%07d", id/500, id)
		if revision > 0 && n == 5 {
			base += "-renamed"
		}
		rec := libraryRecord{Path: base + ".jpg", Owner: 1 + id%l.people, Album: id / 25, Shared: revision == 0 && id%3 == 0}
		var data []byte
		switch {
		case n == 1 && len(l.video) > 0:
			rec.Path = base + ".mp4"
			data = l.video
		case n%20 == 19:
			rec.Path = base + ".xmp"
			rec.Related = id - 1
			data = []byte(fmt.Sprintf(`<x:xmpmeta xmlns:x="adobe:ns:meta/">%d</x:xmpmeta>`, id-1))
		default:
			original := id
			if n%20 == 18 {
				original = id - 1
				rec.Related = original
			}
			version := 0
			if original%l.editEvery == 0 {
				version = revision
			}
			// Fixed-width JPEG comment permits same-size content changes.
			comment := fmt.Sprintf("%08d-%08d", original, version) + strings.Repeat("x", l.padding)
			size := len(comment) + 2
			photo := small
			if n == 0 {
				photo = large
			}
			data = append([]byte{0xff, 0xd8, 0xff, 0xfe, byte(size >> 8), byte(size)}, comment...)
			data = append(data, photo[2:]...)
		}
		if err := enc.Encode(rec); err != nil {
			t.Fatal(err)
		}
		files[rec.Path] = string(data)
		want[strings.TrimPrefix(rec.Path, "guest/library/")] = sha256.Sum256(data)
	}
	// Mock database payload, not a PostgreSQL dump. Verify relationships
	// separately from file contents after recovery.
	files["guest/photos.dump"] = catalog.String() + strings.Repeat(" ", l.databaseBytes)
	return files, want
}

func TestLibraryRecovery(t *testing.T) {
	load := libraryLoad{files: 100, people: 8, editEvery: 11, padding: 256, databaseBytes: 4096}
	if os.Getenv("OIKELA_TEST_LIBRARY_SCALE") == "45000" {
		load.files = 45000
		load.padding = 0
	}
	if os.Getenv("OIKELA_TEST_LIBRARY_VIDEO") == "1" {
		clip, err := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=128x96:rate=5", "-frames:v", "5", "-c:v", "mpeg4", "-threads", "1", "-flags", "+bitexact", "-fflags", "+bitexact", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1").Output()
		if err != nil {
			t.Fatal(err)
		}
		load.video = clip
	}
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	lab := t.TempDir()
	binary, binding, start, stop := disposableRepository(t, ctx, lab)
	const series = "aaaaaaaaaaaaaaaaaaaaaaaa"
	type point struct {
		receipt  backup.Receipt
		expected inventory
		catalog  [32]byte
	}
	var points []point
	if !t.Run("source", func(t *testing.T) {
		client, err := backup.NewClient(binary, t.TempDir(), binding)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		verifier, err := prepareRecoveryVerifier("fixture scale recovery secret")
		if err != nil {
			t.Fatal(err)
		}
		for rev := 0; rev < 2; rev++ {
			files, want := load.build(t, rev)
			id := fmt.Sprintf("%024x", rev+1)
			data := fixtureProfileArchive(t, id, verifier, "", string(coreWithPhotosArchive)+"\n", false, files)
			capture := func() (backup.Receipt, error) {
				return client.Capture(ctx, id, series, func(w io.Writer) error { _, err := w.Write(data); return err }, func(r io.Reader) error {
					return verifyHouseholdArchiveProfile(r, id, verifier, true, coreWithPhotosArchive)
				})
			}
			if rev == 1 {
				stop()
				if _, err := capture(); err == nil {
					t.Fatal("offline repository accepted capture")
				}
				start()
			}
			begin := time.Now()
			receipt, err := capture()
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("revision=%d files=%d archive_bytes=%d capture_and_check=%s", rev, len(want), len(data), time.Since(begin))
			points = append(points, point{receipt, want, sha256.Sum256([]byte(files["guest/photos.dump"]))})
		}
	}) {
		return
	}
	for rev, p := range points {
		t.Run(fmt.Sprintf("restore-%d", rev), func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "recovered")
			begin := time.Now()
			if err := RecoverHouseholdArchive(ctx, binding, p.receipt, target, filepath.Dir(binary), 128<<20); err != nil {
				t.Fatal(err)
			}
			restored := time.Since(begin)
			library := filepath.Join(target, "guest/library")
			if err := p.expected.check(library); err != nil {
				t.Fatal(err)
			}
			catalog, err := os.ReadFile(filepath.Join(target, "guest/photos.dump"))
			if err != nil || sha256.Sum256(catalog) != p.catalog {
				t.Fatal("relationship catalog changed")
			}
			if points[1-rev].expected.check(library) == nil {
				t.Fatal("wrong generation accepted")
			}
			t.Logf("restored=%d retrieval_and_publication=%s with_inventory=%s", len(p.expected), restored, time.Since(begin))
		})
	}
}

// Decimal planning scenarios only. Use bounded inputs to keep all
// arithmetic within int64 even on the largest modeled tier.
func TestLibraryPlanningTiers(t *testing.T) {
	const gb int64 = 1_000_000_000
	for _, size := range []int64{100, 400, 1000, 2000, 5000, 10000, 20000, 40000} {
		bytes := size * gb
		for _, mean := range []int64{250000, 2400000, 25000000} {
			files := (bytes + mean - 1) / mean
			if files*mean < bytes || (files-1)*mean >= bytes {
				t.Fatal("incorrect file count")
			}
			if size == 400 && mean == 250000 && files != 1600000 {
				t.Fatal("dense case mismatch")
			}
			// 20% derivatives plus 5% working space, 20% free. Backup
			// includes 30 days at 0.5% unique daily change before free space.
			live, backupBytes, restore := bytes*125/80, bytes*135/80, bytes*240/100
			if size == 400 && (live != 625*gb || backupBytes != 675*gb || restore != 960*gb) {
				t.Fatal("400 GB scenario mismatch")
			}
			t.Logf("model only originals_GB=%d mean_bytes=%d files=%d live_bytes=%d backup_bytes=%d restore_bytes=%d", size, mean, files, live, backupBytes, restore)
		}
	}
}

func TestLibraryInventory(t *testing.T) {
	l := libraryLoad{files: 100, people: 20, editEvery: 11}
	before, want := l.build(t, 0)
	after, updated := l.build(t, 1)
	prefix := "guest/library/0000/"
	if len(want) != 100 || len(updated) != 100 || before[prefix+"0000017.jpg"] != before[prefix+"0000018.jpg"] || before[prefix+"0000005.jpg"] != after[prefix+"0000005-renamed.jpg"] {
		t.Fatal("duplicate or rename mismatch")
	}
	if _, ok := after[prefix+"0000004.jpg"]; ok || after[prefix+"0000101.jpg"] == "" {
		t.Fatal("deletion or upload missing")
	}
	original, edit := before[prefix+"0000011.jpg"], after[prefix+"0000011.jpg"]
	if original == edit || len(original) != len(edit) {
		t.Fatal("expected same-size edit")
	}
	photo, err := jpeg.Decode(strings.NewReader(before[prefix+"0000000.jpg"]))
	if err != nil || photo.Bounds().Dx() != 4096 || photo.Bounds().Dy() != 3072 {
		t.Fatal("large JPEG does not decode")
	}
	for revision, files := range []map[string]string{before, after} {
		dec := json.NewDecoder(strings.NewReader(strings.TrimPrefix(files["guest/photos.dump"], "PGDMP")))
		for i := 0; i < l.files; i++ {
			var r libraryRecord
			if err := dec.Decode(&r); err != nil || files[r.Path] == "" || r.Owner < 1 || r.Owner > l.people || r.Shared != (revision == 0 && i%3 == 0) {
				t.Fatalf("invalid relationship %d", i)
			}
		}
	}
	// Retain an independent expectation across many generations and
	// separate catalog growth from the number and size of originals.
	l.databaseBytes = 8192
	expanded, same := l.build(t, 1)
	if len(expanded["guest/photos.dump"])-len(after["guest/photos.dump"]) != 8192 || !maps.Equal(updated, same) {
		t.Fatal("catalog growth changed library")
	}
	for rev := 2; rev <= 12; rev++ {
		_, current := l.build(t, rev)
		if current["0000/0000011.jpg"] == updated["0000/0000011.jpg"] || current["0000/0000012.jpg"] != updated["0000/0000012.jpg"] {
			t.Fatal("unexpected churn")
		}
	}
}

func TestLibraryInventoryRejectsDrift(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "image")
	want := inventory{"image": sha256.Sum256([]byte("original"))}
	if err := want.check(root); err == nil {
		t.Fatal("accepted missing original")
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(file, "modified")
	if err := want.check(root); err == nil {
		t.Fatal("accepted same-size corruption")
	}
	write(file, "original")
	if err := want.check(root); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(root, "deleted"), "old")
	if err := want.check(root); err == nil {
		t.Fatal("accepted reappearing deletion")
	}
}
