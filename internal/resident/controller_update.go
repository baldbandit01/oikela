package resident

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	releaseCheckFile = "controller-release-check.json"
	updateStateFile  = "controller-update.json"
	maxUpdateArchive = 64 << 20
	controllerUnit   = "oikela-controller.service"
)

// Only packaged stable builds opt into the official channel.
var releaseChannel string

const (
	latestURL    = "https://api.github.com/repos/baldbandit01/oikela/releases/latest"
	downloadBase = "https://github.com/baldbandit01/oikela/releases/download/v"
)

func archiveName(version string) string { return "oikela-" + version + "-linux-amd64.tar.gz" }

const versionCore = `(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})`

var stableVersion = regexp.MustCompile("^" + versionCore + "$")

// Health checks must identify a restored prerelease without enabling its update channel.
var packagedVersion = regexp.MustCompile("^" + versionCore + `(-[A-Za-z][A-Za-z0-9-]*\.(0|[1-9][0-9]{0,8}))?$`)

type controllerRelease struct {
	Version string `json:"version"`
	SHA256  string `json:"archive_sha256"`
	Notes   string `json:"notes"`
}

func (release controllerRelease) valid() bool {
	hash, err := hex.DecodeString(release.SHA256)
	return stableVersion.MatchString(release.Version) && err == nil && len(hash) == sha256.Size &&
		release.SHA256 == strings.ToLower(release.SHA256) && strings.TrimSpace(release.Notes) != "" && len(release.Notes) <= 12000
}

func newerRelease(current, next string) bool {
	if !stableVersion.MatchString(current) || !stableVersion.MatchString(next) {
		return false
	}
	left, right := strings.Split(current, "."), strings.Split(next, ".")
	for i := range left {
		a, _ := strconv.Atoi(left[i])
		b, _ := strconv.Atoi(right[i])
		if a != b {
			return b > a
		}
	}
	return false
}

type releaseCheck struct {
	At      time.Time
	Release controllerRelease
	Error   string
}

type updateState struct {
	Release         controllerRelease
	Status, Message string
}

func (state updateState) busy() bool { return state.Status == "queued" || state.Status == "installing" }

func updateClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

// Only immutable asset requests can follow a signed CDN redirect. Never
// forward headers, accept cookies or persist errors containing signed URLs.
func assetRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) == 0 || len(via) > 3 || via[0].URL.Host != "github.com" ||
		u.Scheme != "https" || u.Host != "release-assets.githubusercontent.com" ||
		u.User != nil || u.Fragment != "" {
		return http.ErrUseLastResponse
	}
	req.Header = make(http.Header)
	return nil
}

func releaseGET(ctx context.Context, client *http.Client, address string) (*http.Response, error) {
	endpoint, err := url.Parse(address)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" ||
		endpoint.User != nil || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" {
		return nil, fmt.Errorf("controller update channel requires a configured HTTPS endpoint")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("invalid release URL")
	}
	c := *client
	c.Jar = nil
	c.CheckRedirect = assetRedirect
	response, err := c.Do(request)
	if err != nil {
		return nil, fmt.Errorf("could not download the GitHub release")
	}
	if response.StatusCode != 200 {
		response.Body.Close()
		return nil, fmt.Errorf("GitHub returned HTTP %d", response.StatusCode)
	}
	return response, nil
}

func releaseData(ctx context.Context, client *http.Client, address string, limit int64) ([]byte, error) {
	response, err := releaseGET(ctx, client, address)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, fmt.Errorf("invalid GitHub release response")
	}
	return data, nil
}

func fetchControllerRelease(ctx context.Context, client *http.Client, address string) (controllerRelease, error) {
	var empty controllerRelease
	data, err := releaseData(ctx, client, address, 1<<20)
	if err != nil {
		return empty, err
	}
	var latest struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease *bool
		Assets            []struct{ Name, Digest, State string }
	}
	if json.Unmarshal(data, &latest) != nil || latest.Draft == nil || *latest.Draft || latest.Prerelease == nil || *latest.Prerelease ||
		!strings.HasPrefix(latest.Tag, "v") || !stableVersion.MatchString(latest.Tag[1:]) {
		return empty, fmt.Errorf("GitHub Latest does not identify a stable release")
	}
	version := latest.Tag[1:]
	assets := map[string]string{}
	for _, a := range latest.Assets {
		if _, duplicate := assets[a.Name]; duplicate || a.State != "uploaded" {
			return empty, fmt.Errorf("ambiguous or incomplete GitHub release")
		}
		assets[a.Name] = a.Digest
	}
	const manifest = "controller-release.json"
	if assets[manifest] == "" || assets[archiveName(version)] == "" {
		return empty, fmt.Errorf("missing controller release assets or digests")
	}
	data, err = releaseData(ctx, client, downloadBase+version+"/"+manifest, 80<<10)
	if err != nil {
		return empty, err
	}
	var release controllerRelease
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != assets[manifest] ||
		decoder.Decode(&release) != nil || decoder.Decode(&struct{}{}) != io.EOF || !release.valid() ||
		release.Version != version || assets[archiveName(version)] != "sha256:"+release.SHA256 {
		return empty, fmt.Errorf("GitHub release assets do not match the controller manifest")
	}
	return release, nil
}

func checkControllerRelease(ctx context.Context, dir string) error {
	var previous releaseCheck
	if err := readPrivateJSON(dir, releaseCheckFile, &previous); err != nil {
		return err
	}
	if releaseChannel != "github" {
		return fmt.Errorf("this build has no stable update channel")
	}
	release, err := fetchControllerRelease(ctx, updateClient(15*time.Second), latestURL)
	previous.At = time.Now().UTC()
	if err == nil {
		previous.Release, previous.Error = release, ""
	} else {
		previous.Error = err.Error()
	}
	return writeUpdateJSON(dir, releaseCheckFile, previous)
}

func dailyReleaseChecks(ctx context.Context, dir string) {
	if releaseChannel != "github" {
		return
	}
	timer := time.NewTicker(time.Hour)
	defer timer.Stop()
	for {
		var previous releaseCheck
		if err := readPrivateJSON(dir, releaseCheckFile, &previous); err == nil &&
			time.Since(previous.At) >= 24*time.Hour && ctx.Err() == nil {
			_ = checkControllerRelease(ctx, dir)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

func writeUpdateJSON(dir, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, name), data)
}

func enrolledUpdateExecutable(dir string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || os.Geteuid() == 0 || dir != filepath.Join(home, ".local/share/oikela/controller/state") {
		return "", fmt.Errorf("updates are available on an enrolled, non-root controller guest")
	}
	expected := filepath.Join(filepath.Dir(dir), "oikela")
	path, err := os.Executable()
	if err != nil || path != expected {
		return "", fmt.Errorf("controller is not running its installed executable")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("installed controller executable is not a regular file")
	}
	return path, nil
}

func downloadUpdateBinary(ctx context.Context, release controllerRelease, scratch string) (string, error) {
	if releaseChannel != "github" || !release.valid() {
		return "", fmt.Errorf("invalid reviewed update")
	}
	archive := archiveName(release.Version)
	response, err := releaseGET(ctx, updateClient(2*time.Minute), downloadBase+release.Version+"/"+archive)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	return extractUpdateBinary(response.Body, release.SHA256, scratch)
}

func extractUpdateBinary(source io.Reader, digest, scratch string) (string, error) {
	archive := filepath.Join(scratch, "release.tar.gz")
	f, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(source, maxUpdateArchive+1))
	if err != nil || size > maxUpdateArchive || hex.EncodeToString(hash.Sum(nil)) != digest {
		return "", fmt.Errorf("controller archive does not match the reviewed checksum")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	reader, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	files := tar.NewReader(io.LimitReader(reader, 128<<20))
	binary := filepath.Join(scratch, "new-oikela")
	found := false
	for {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		if header.Name != "oikela-linux-amd64" {
			continue
		}
		if found || header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > maxUpdateArchive {
			return "", fmt.Errorf("invalid controller executable in the verified archive")
		}
		out, err := os.OpenFile(binary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
		if err != nil {
			return "", err
		}
		_, writeErr := io.Copy(out, files)
		if err := errors.Join(writeErr, out.Sync(), out.Close()); err != nil {
			return "", err
		}
		found = true
	}
	if !found {
		return "", fmt.Errorf("verified archive is missing the controller executable")
	}
	return binary, nil
}

func restartController(ctx context.Context) error {
	return exec.CommandContext(ctx, "systemctl", "--user", "restart", controllerUnit).Run()
}

// VerifyRunningController checks the claimed controller after update or offline recovery.
func VerifyRunningController(ctx context.Context, version string) error {
	wait, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	client := updateClient(time.Second)
	client.Transport = &http.Transport{} // The health check is guest-local.
	defer client.CloseIdleConnections()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		req, err := http.NewRequestWithContext(wait, http.MethodGet, "http://127.0.0.1:18794/claim", nil)
		if err != nil {
			return err
		}
		if response, err := client.Do(req); err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusSeeOther && response.Header.Get("X-Oikela-Controller") == "resident" && response.Header.Get("X-Oikela-Version") == version {
				return nil
			}
		}
		select {
		case <-wait.Done():
			return fmt.Errorf("controller did not respond with the expected release %s", version)
		case <-ticker.C:
		}
	}
}

func swapControllerBinary(active, candidate string, check func(string) error, oldVersion, newVersion string) error {
	backup := active + ".previous-update"
	if err := os.Link(active, backup); err != nil {
		return fmt.Errorf("could not preserve the installed controller executable: %w", err)
	}
	if err := os.Rename(candidate, active); err != nil {
		return errors.Join(err, os.Remove(backup))
	}
	if err := check(newVersion); err != nil {
		if restoreErr := os.Rename(backup, active); restoreErr != nil {
			return fmt.Errorf("update failed and rollback needs attention: %w", errors.Join(err, restoreErr))
		}
		if restoreErr := check(oldVersion); restoreErr != nil {
			return fmt.Errorf("previous executable restored but its service needs attention: %w", errors.Join(err, restoreErr))
		}
		return fmt.Errorf("update did not pass its health check; the previous release was restored: %w", err)
	}
	if err := os.Remove(backup); err != nil {
		return fmt.Errorf("new release is running but its rollback copy could not be removed: %w", err)
	}
	return nil
}

// ApplyControllerUpdate runs in a separate systemd user unit so restarting the
// web service cannot interrupt its verification or rollback.
func ApplyControllerUpdate(ctx context.Context, dir, running string) error {
	active, err := enrolledUpdateExecutable(dir)
	if err != nil {
		return err
	}
	var state updateState
	if err := readPrivateJSON(dir, updateStateFile, &state); err != nil {
		return err
	}
	if state.Status != "queued" || !state.Release.valid() || !newerRelease(running, state.Release.Version) {
		return fmt.Errorf("no authorized controller update is queued")
	}
	state.Status, state.Message = "installing", "Downloading and verifying the approved release."
	if err := writeUpdateJSON(dir, updateStateFile, state); err != nil {
		return err
	}
	err = func() error {
		scratch, err := os.MkdirTemp(filepath.Dir(active), ".update-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(scratch)
		candidate, err := downloadUpdateBinary(ctx, state.Release, scratch)
		if err != nil {
			return err
		}
		versionCheck, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		out, err := exec.CommandContext(versionCheck, candidate, "resident", "--state", dir, "version").Output()
		if err != nil || strings.TrimSpace(string(out)) != state.Release.Version {
			return fmt.Errorf("the verified archive does not contain the expected controller version")
		}
		return swapControllerBinary(active, candidate, func(version string) error {
			// Rollback has its own time budget if installation was interrupted.
			restart, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			if err := restartController(restart); err != nil {
				return err
			}
			return VerifyRunningController(restart, version)
		}, running, state.Release.Version)
	}()
	state.Status, state.Message = "ready", "Controller update installed and verified."
	if err != nil {
		state.Status, state.Message = "failed", err.Error()
	}
	return errors.Join(err, writeUpdateJSON(dir, updateStateFile, state))
}
