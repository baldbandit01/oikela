package proxmox

import (
	"crypto/sha512"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

const imageBuild = "20261123-2671"
const imageName = "debian-13-genericcloud-amd64-" + imageBuild + ".qcow2"
const imagePath = imageBuild + "/" + imageName

// Supply publisher files only. An unplanned lookup (including latest on retry)
// must never leave the test process.
func fixturePublisher(t *testing.T, files map[string]string, seen ...*[]string) {
	t.Helper()
	prior := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prior })
	http.DefaultTransport = transportFunc(func(req *http.Request) (*http.Response, error) {
		key, ok := strings.CutPrefix(req.URL.String(), debianCloud)
		if len(seen) != 0 {
			*seen[0] = append(*seen[0], key)
		}
		body, found := files[key]
		if !ok || !found {
			return nil, fmt.Errorf("unexpected lookup %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
}

func TestImageReviewResolution(t *testing.T) {
	hash := strings.Repeat("a", 128)
	alias := hash + "  debian-13-genericcloud-amd64.qcow2\n"
	dated := hash + " *" + imageName + "\n"
	for _, tc := range []struct {
		name, latest, manifest string
		valid                  bool
	}{
		{"alias only", alias, dated, true},
		{"extra fields", dated, dated + strings.TrimSpace(dated) + " extra", false},
		{"dated alone", dated, dated, true},
		{"matching alias", alias + dated, dated, true},
		{"duplicate alias", alias + alias + dated, dated, false},
		{"invalid alias", strings.Replace(alias, hash, "bad", 1) + dated, dated, false},
		{"duplicate dated", dated + dated, dated, false},
		{"multiple builds", dated + strings.Replace(dated, imageBuild, "20261123-2672", 1), dated, false},
		{"conflict", strings.Replace(alias, hash, strings.Repeat("b", 128), 1) + dated, dated, false},
		{"changed manifest", dated, strings.Replace(dated, hash, strings.Repeat("b", 128), 1), false},
		{"other architecture", strings.ReplaceAll(dated, "amd64", "arm64"), dated, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixturePublisher(t, map[string]string{
				"":                         `href="` + imageBuild + `/"`,
				"latest/SHA512SUMS":        tc.latest,
				imageBuild + "/SHA512SUMS": tc.manifest,
			})
			address, digest, err := ResolveDebianVM(t.Context())
			if (err == nil) != tc.valid || tc.valid && (address != debianCloud+imagePath || digest != hash) {
				t.Fatalf("unexpected result %q %q %v", address, digest, err)
			}
		})
	}
}

func TestImageReviewAliasFallbackTwoBuilds(t *testing.T) {
	hash := strings.Repeat("a", 128)
	other := strings.Repeat("b", 128)
	newBuild := "20261124-2672"
	newName := "debian-13-genericcloud-amd64-" + newBuild + ".qcow2"
	for _, tc := range []struct {
		name, newest string
		valid        bool
	}{
		{"clean nonmatch", other + "  " + newName + "\n", true},
		{"duplicate matching rows", hash + "  " + newName + "\n" + hash + "  " + newName + "\n", false},
		{"malformed matching row", "bad  " + newName + "\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixturePublisher(t, map[string]string{
				"":                         `href="` + imageBuild + `/" href="` + newBuild + `/"`,
				"latest/SHA512SUMS":        hash + "  debian-13-genericcloud-amd64.qcow2\n",
				newBuild + "/SHA512SUMS":   tc.newest,
				imageBuild + "/SHA512SUMS": hash + "  " + imageName + "\n",
			})
			address, digest, err := ResolveDebianVM(t.Context())
			if (err == nil) != tc.valid || tc.valid && (address != debianCloud+imagePath || digest != hash) {
				t.Fatalf("unexpected fallback %q %q %v", address, digest, err)
			}
		})
	}
}

func TestImageReviewAliasFallbackStopsOnUnreadableNewerManifest(t *testing.T) {
	hash := strings.Repeat("a", 128)
	newBuild := "20261124-2672"
	// The older build matches the alias. Its presence must not turn a failed
	// read of the newer dated list into an approved image selection.
	files := map[string]string{
		"":                         `href="` + imageBuild + `/" href="` + newBuild + `/"`,
		"latest/SHA512SUMS":        hash + "  debian-13-genericcloud-amd64.qcow2\n",
		imageBuild + "/SHA512SUMS": hash + "  " + imageName + "\n",
	}
	fixturePublisher(t, files)
	if address, digest, err := ResolveDebianVM(t.Context()); err == nil || address != "" || digest != "" {
		t.Fatalf("unreadable newer dated manifest selected older bytes: %q %q %v", address, digest, err)
	}
	newName := "debian-13-genericcloud-amd64-" + newBuild + ".qcow2"
	files[newBuild+"/SHA512SUMS"] = strings.Repeat("b", 128) + "  " + newName + "\n"
	if address, digest, err := ResolveDebianVM(t.Context()); err != nil || address != debianCloud+imagePath || digest != hash {
		t.Fatalf("retry with a readable clean nonmatch did not select reviewed older bytes: %q %q %v", address, digest, err)
	}
}

func TestImageReviewAliasFallbackOrdersSameDayRevisionsNumerically(t *testing.T) {
	hash := strings.Repeat("a", 128)
	newBuild, oldBuild := "20261124-10", "20261124-9"
	oldName := "debian-13-genericcloud-amd64-" + oldBuild + ".qcow2"
	newName := "debian-13-genericcloud-amd64-" + newBuild + ".qcow2"
	files := map[string]string{
		"":                       `href="` + oldBuild + `/" href="` + newBuild + `/"`,
		"latest/SHA512SUMS":      hash + "  debian-13-genericcloud-amd64.qcow2\n",
		oldBuild + "/SHA512SUMS": hash + "  " + oldName + "\n",
	}
	fixturePublisher(t, files)
	if address, digest, err := ResolveDebianVM(t.Context()); err == nil || address != "" || digest != "" {
		t.Fatalf("unreadable same-day newer revision selected older bytes: %q %q %v", address, digest, err)
	}
	files[newBuild+"/SHA512SUMS"] = strings.Repeat("b", 128) + "  " + newName + "\n"
	if address, digest, err := ResolveDebianVM(t.Context()); err != nil || address != debianCloud+oldBuild+"/"+oldName || digest != hash {
		t.Fatalf("same-day retry did not select matching older revision after clean nonmatch: %q %q %v", address, digest, err)
	}
}

func TestImageReviewAliasFallbackRefusesReadableMissingCandidate(t *testing.T) {
	hash := strings.Repeat("a", 128)
	newBuild := "20261124-2672"
	newName := "debian-13-genericcloud-amd64-" + newBuild + ".qcow2"
	for _, newest := range []string{"", strings.Repeat("b", 128) + "  unrelated-image.qcow2\n"} {
		t.Run(fmt.Sprintf("newest-bytes-%d", len(newest)), func(t *testing.T) {
			files := map[string]string{
				"":                         `href="` + imageBuild + `/" href="` + newBuild + `/"`,
				"latest/SHA512SUMS":        hash + "  debian-13-genericcloud-amd64.qcow2\n",
				newBuild + "/SHA512SUMS":   newest,
				imageBuild + "/SHA512SUMS": hash + "  " + imageName + "\n",
			}
			fixturePublisher(t, files)
			if address, digest, err := ResolveDebianVM(t.Context()); err == nil || address != "" || digest != "" {
				t.Fatalf("missing newer candidate selected older bytes: %q %q %v", address, digest, err)
			}
			files[newBuild+"/SHA512SUMS"] = strings.Repeat("b", 128) + "  " + newName + "\n"
			if address, digest, err := ResolveDebianVM(t.Context()); err != nil || address != debianCloud+imagePath || digest != hash {
				t.Fatalf("valid nonmatch did not permit exact older candidate: %q %q %v", address, digest, err)
			}
		})
	}
}

func TestImageReviewAliasFallbackRefusesEquivalentRevisionSpelling(t *testing.T) {
	hash := strings.Repeat("a", 128)
	files := map[string]string{
		"":                       `href="20261124-9/" href="20261124-09/"`,
		"latest/SHA512SUMS":      hash + "  debian-13-genericcloud-amd64.qcow2\n",
		"20261124-9/SHA512SUMS":  hash + "  debian-13-genericcloud-amd64-20261124-9.qcow2\n",
		"20261124-09/SHA512SUMS": hash + "  debian-13-genericcloud-amd64-20261124-09.qcow2\n",
	}
	var seen []string
	fixturePublisher(t, files, &seen)
	if address, digest, err := ResolveDebianVM(t.Context()); err == nil || !strings.Contains(err.Error(), "ambiguous Debian build revisions") || address != "" || digest != "" {
		t.Fatalf("equivalent build names selected a candidate: %q %q %v", address, digest, err)
	}
	for _, key := range seen {
		if strings.HasSuffix(key, "/SHA512SUMS") && key != "latest/SHA512SUMS" {
			t.Fatalf("dated list requested before resolving build ambiguity: %q", key)
		}
	}
}

func TestImageReviewAliasFallbackLimitsCandidateSearch(t *testing.T) {
	hash := strings.Repeat("a", 128)
	files := map[string]string{"latest/SHA512SUMS": hash + "  debian-13-genericcloud-amd64.qcow2\n"}
	for revision := 1; revision <= 11; revision++ {
		build := fmt.Sprintf("20261124-%d", revision)
		files[""] += `href="` + build + `/" `
		name := "debian-13-genericcloud-amd64-" + build + ".qcow2"
		candidateHash := strings.Repeat("b", 128)
		if revision == 1 {
			candidateHash = hash
		}
		files[build+"/SHA512SUMS"] = candidateHash + "  " + name + "\n"
	}
	fixturePublisher(t, files)
	if address, digest, err := ResolveDebianVM(t.Context()); err == nil || address != "" || digest != "" {
		t.Fatalf("candidate outside the ten-build limit was selected: %q %q %v", address, digest, err)
	}
	tenth := "20261124-2"
	files[tenth+"/SHA512SUMS"] = hash + "  debian-13-genericcloud-amd64-" + tenth + ".qcow2\n"
	if address, digest, err := ResolveDebianVM(t.Context()); err != nil || address != debianCloud+tenth+"/debian-13-genericcloud-amd64-"+tenth+".qcow2" || digest != hash {
		t.Fatalf("tenth candidate was not selected after nine clean nonmatches: %q %q %v", address, digest, err)
	}
}

func TestImageReviewRetry(t *testing.T) {
	dir := t.TempDir()
	data := "fixture content"
	hash := fmt.Sprintf("%x", sha512.Sum512([]byte(data)))
	plan := WorkloadPlan{ImageURL: debianCloud + imagePath, ImageChecksum: hash}
	files := map[string]string{imageBuild + "/SHA512SUMS": hash + "  " + imageName, imagePath: data[:3]}
	fixturePublisher(t, files)
	if _, err := downloadReviewedVM(t.Context(), plan, dir); err == nil {
		t.Fatal("truncated image accepted")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("partial download left behind", err)
	}
	files[imagePath] = data
	file, err := downloadReviewedVM(t.Context(), plan, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if got, err := io.ReadAll(file); err != nil || string(got) != data {
		t.Fatal("retry did not provide approved bytes", err)
	}
}
