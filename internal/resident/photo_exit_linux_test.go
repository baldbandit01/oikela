package resident

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// Separate from the #70 path and the independent-builder #132 experiment.
// Only invented source tables, synthetic PNGs and a data-only destination.
func TestPhotosDataExit(t *testing.T) {
	pg := os.Getenv("OIKELA_TEST_POSTGRES")
	if pg == "" {
		t.Skip("set OIKELA_TEST_POSTGRES for the private source database")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	db, stop := recoveryPostgres(t, ctx, pg, filepath.Join(t.TempDir(), "db"))
	query := func(sql string) []byte { return db("psql", "-Xq", "-v", "ON_ERROR_STOP=1", "-c", sql) }
	source, transfer, dest := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(dir, name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(dir, name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	digest := func(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
	hashes := map[string]string{}
	for i, id := range []string{"a", "b", "c"} {
		img := image.NewRGBA(image.Rect(0, 0, 2, 1))
		img.Set(0, 0, color.RGBA{uint8(i + 1), 2, 3, 255})
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		hashes[id] = digest(b.Bytes())
		write(source, id+".png", b.Bytes())
	}
	query(fmt.Sprintf(`
 CREATE TABLE originals(photo text PRIMARY KEY, filename text, caption text, owner text, intent text, sha256 text, private_token text);
 INSERT INTO originals VALUES
 ('a','IMG.png',E'Lake, "dawn"\nCafé','person-1','revoked','%s','hidden'),
 ('b','IMG.png','Winter','person-1','private','%s','hidden'),
 ('c','other.png','Borrowed','person-2','shared','%s','hidden');
 CREATE TABLE albums(photo text, album text);
 INSERT INTO albums VALUES ('a','Family'),('a','Trips'),('b','Trips'),('c','Family');`, hashes["a"], hashes["b"], hashes["c"]))
	const exportSQL = `COPY (SELECT photo,filename,caption,album,owner,intent,sha256
 FROM originals JOIN albums USING(photo) WHERE owner='person-1'
 ORDER BY photo,album) TO STDOUT WITH CSV HEADER`
	catalog := query(exportSQL)
	if bytes.Contains(catalog, []byte("hidden")) || bytes.Contains(catalog, []byte("person-2")) {
		t.Fatal("private fields or borrowed original exported")
	}
	limits := []byte("Private local copy. Accounts, permissions, links, edits and album sharing do not transfer. Owner and previous sharing labels grant no access.")
	write(transfer, "photos.csv", catalog)
	write(transfer, "limits.txt", limits)
	rows, err := csv.NewReader(bytes.NewReader(catalog)).ReadAll()
	if err != nil || len(rows) != 4 {
		t.Fatal("unexpected album membership", err)
	}
	copied := map[string]bool{}
	for _, row := range rows[1:] {
		id := row[0]
		if id != "a" && id != "b" {
			t.Fatal("borrowed photo included")
		}
		if !copied[id] {
			write(transfer, id+".png", read(source, id+".png"))
			copied[id] = true
		}
	}
	if !bytes.Equal(catalog, query(exportSQL)) {
		t.Fatal("source catalog changed")
	}
	stop()
	reader, err := filepath.Abs("testdata/read_photo_exit.py")
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dest, "photos.sqlite")
	run := func(action, wantError string) []byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, "python3", "-I", "-S", reader, action, destination)
		cmd.Dir = transfer
		if action == "inspect" {
			cmd.Dir = dest
		}
		cmd.Env = []string{"LC_ALL=C.UTF-8", "PATH=" + os.Getenv("PATH")}
		var diagnostic bytes.Buffer
		cmd.Stderr = &diagnostic
		out, err := cmd.Output()
		if (wantError == "" && err != nil) || (wantError != "" && (err == nil || !bytes.Contains(diagnostic.Bytes(), []byte(wantError)))) {
			t.Fatalf("reader error %v, diagnostic %s", err, diagnostic.String())
		}
		return out
	}
	reviewed := digest(bytes.Join([][]byte{catalog, limits}, []byte{0}))
	run("unreviewed", "review the current catalog")
	write(transfer, "limits.txt", []byte("changed"))
	run(reviewed, "review the current catalog")
	write(transfer, "limits.txt", limits)
	// Even a newly reviewed catalog cannot confer rights.
	for _, altered := range [][]byte{
		bytes.ReplaceAll(catalog, []byte("revoked"), []byte("active")),
		bytes.ReplaceAll(catalog, []byte("person-1"), []byte("person-2")),
	} {
		write(transfer, "photos.csv", altered)
		run(digest(bytes.Join([][]byte{altered, limits}, []byte{0})), "unsupported ownership or sharing")
	}
	write(transfer, "photos.csv", catalog)
	write(transfer, "b.png", []byte("truncated"))
	run(reviewed, "original changed")
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 0 {
		t.Fatal("partial destination left behind", err)
	}
	write(transfer, "b.png", read(source, "b.png"))
	run(reviewed, "")
	prior := read(dest, "photos.sqlite")
	run(reviewed, "File exists")
	if !bytes.Equal(prior, read(dest, "photos.sqlite")) {
		t.Fatal("retry replaced existing destination")
	}
	if err := os.Rename(transfer, transfer+".offline"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(transfer+".offline", transfer); err != nil {
			t.Error(err)
		}
	})
	type report struct {
		Tables         []string
		Photos, Albums [][]string
	}
	var got struct {
		report
		Originals map[string][]byte
	}
	if err := json.Unmarshal(run("inspect", ""), &got); err != nil {
		t.Fatal(err)
	}
	want := report{[]string{"albums", "photos"}, [][]string{
		{"a", "IMG.png", "Lake, \"dawn\"\nCafé", "person-1", "revoked", hashes["a"]},
		{"b", "IMG.png", "Winter", "person-1", "private", hashes["b"]},
	}, [][]string{{"Family", "a"}, {"Trips", "a"}, {"Trips", "b"}}}
	if !reflect.DeepEqual(got.report, want) || len(got.Originals) != 2 {
		t.Fatalf("destination lost or widened data %+v", got.report)
	}
	for _, id := range []string{"a", "b"} {
		data := got.Originals[id]
		if _, err := png.Decode(bytes.NewReader(data)); err != nil || digest(data) != hashes[id] {
			t.Fatal("destination photo failed independent read", id, err)
		}
	}
	for id, hash := range hashes {
		if digest(read(source, id+".png")) != hash {
			t.Fatal("source original changed")
		}
	}
}
