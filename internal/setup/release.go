// Package setup retrieves verified workstation kits without development tools.
package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const repository = "https://api.github.com/repos/baldbandit01/oikela/"

var number = `(0|[1-9][0-9]{0,8})`
var stable = regexp.MustCompile(`^v` + number + `\.` + number + `\.` + number + `$`)
var experimental = regexp.MustCompile(`^v` + number + `\.` + number + `\.` + number + `-(alpha|beta|rc)\.[1-9][0-9]{0,8}$`)
var active = regexp.MustCompile(`^v0\.4\.0-alpha\.([1-9][0-9]{0,8})$`)
var checksum = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

type Asset struct {
	Name          string
	ID            int64
	State, Digest string
	Size          int64
}
type Release struct {
	Tag        string `json:"tag_name"`
	Revision   string `json:"target_commitish"`
	Draft      bool
	Prerelease bool
	Published  string `json:"published_at"`
	Assets     []Asset
}

type Client struct {
	HTTP     *http.Client
	Token    string
	Progress io.Writer
}

// New restricts redirects before any authenticated request. Credentials never
// reach a CDN, a provider, error text, persisted state, or a child process.
func New(token string, progress io.Writer) *Client {
	return &Client{Token: token, Progress: progress, HTTP: &http.Client{Timeout: 10 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Port() != "" ||
				(req.URL.Host != "api.github.com" && req.URL.Host != "release-assets.githubusercontent.com") {
				return fmt.Errorf("download redirect was refused")
			}
			if req.URL.Host != "api.github.com" {
				req.Header.Del("Authorization")
			}
			return nil
		}}}
}

func (c *Client) request(ctx context.Context, path, accept string) (*http.Response, error) {
	// Only paths constructed from validated tags or numeric asset IDs enter here.
	for attempt := 1; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "GET", repository+path, nil)
		if err != nil {
			return nil, fmt.Errorf("invalid download request")
		}
		req.Header.Set("Accept", accept)
		req.Header.Set("User-Agent", "Oikela-Setup")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := c.HTTP.Do(req)
		if err == nil && resp.StatusCode == 200 {
			return resp, nil
		}
		retry := err != nil
		status := 0
		if resp != nil {
			status = resp.StatusCode
			resp.Body.Close()
			retry = status == 429 || status >= 500
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !retry || attempt == 3 {
			switch status {
			case 401, 403, 404:
				return nil, fmt.Errorf("release unavailable (HTTP %d). Check your selection and access; private builds need -private or an existing GitHub login. Stable may not be published yet", status)
			default:
				return nil, fmt.Errorf("download failed. Check your internet connection and retry; no server changes were made")
			}
		}
		fmt.Fprintf(c.Progress, "Connection interrupted; retrying (%d/3)…\n", attempt+1)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
	panic("unreachable")
}

func (c *Client) metadata(ctx context.Context, path string, out any) error {
	resp, err := c.request(ctx, path, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("release information was interrupted; retry")
	}
	if err = json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("invalid release information; retry or contact the publisher")
	}
	return nil
}

func (c *Client) Resolve(ctx context.Context, channel string) (Release, error) {
	var r Release
	requested := channel
	if channel == "experimental" || channel == "prerelease" {
		best := 0
		for page := 1; page <= 1000; page++ {
			var batch []Release
			if err := c.metadata(ctx, fmt.Sprintf("releases?per_page=100&page=%d", page), &batch); err != nil {
				return r, err
			}
			if len(batch) > 100 {
				return r, fmt.Errorf("invalid release page")
			}
			for _, item := range batch {
				if m := active.FindStringSubmatch(item.Tag); m != nil && !item.Draft && item.Prerelease && item.Published != "" {
					n, _ := strconv.Atoi(m[1])
					if n > best {
						best = n
						channel = item.Tag
					}
				}
			}
			if len(batch) < 100 {
				break
			}
			if page == 1000 {
				return r, fmt.Errorf("too many releases; choose an exact version")
			}
		}
		if best == 0 {
			return r, fmt.Errorf("no published experimental build on the active line; choose stable or an exact version")
		}
	}
	path := "releases/tags/" + channel
	if channel == "stable" {
		path = "releases/latest"
	} else if !stable.MatchString(channel) && !experimental.MatchString(channel) {
		return r, fmt.Errorf("choose stable, experimental, or an exact tag such as v0.4.0-alpha.1")
	}
	if err := c.metadata(ctx, path, &r); err != nil {
		return r, err
	}
	isPre := experimental.MatchString(r.Tag)
	if r.Draft || r.Published == "" || (!isPre && !stable.MatchString(r.Tag)) || r.Prerelease != isPre ||
		(requested == "stable" && isPre) || (channel != "stable" && r.Tag != channel) {
		return r, fmt.Errorf("release does not match the requested selection; stopped")
	}
	var ref struct {
		Object struct {
			Type string
			SHA  string
		}
	}
	if err := c.metadata(ctx, "git/ref/tags/"+r.Tag, &ref); err != nil {
		return r, err
	}
	for depth := 0; ref.Object.Type == "tag" && depth < 3; depth++ {
		if !regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(ref.Object.SHA) {
			return r, fmt.Errorf("invalid release tag")
		}
		if err := c.metadata(ctx, "git/tags/"+ref.Object.SHA, &ref); err != nil {
			return r, err
		}
	}
	if ref.Object.Type != "commit" || !regexp.MustCompile(`^[a-f0-9]{40}$`).MatchString(ref.Object.SHA) {
		return r, fmt.Errorf("release tag does not identify an exact commit")
	}
	r.Revision = ref.Object.SHA
	return r, nil
}

func (r Release) Asset(name string) (Asset, error) {
	var result Asset
	count := 0
	for _, a := range r.Assets {
		if a.Name == name {
			result = a
			count++
		}
	}
	if count != 1 || result.ID <= 0 || result.State != "uploaded" || !checksum.MatchString(result.Digest) || result.Size <= 0 || result.Size > 1<<30 {
		return result, fmt.Errorf("missing or invalid verified asset %s; contact the publisher", name)
	}
	return result, nil
}

func verify(path string, a Asset) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != a.Size {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == strings.TrimPrefix(a.Digest, "sha256:")
}

func (c *Client) Download(ctx context.Context, dir string, a Asset) (string, error) {
	path := filepath.Join(dir, a.Name)
	if filepath.Base(a.Name) != a.Name || strings.ContainsAny(a.Name, `/\`) {
		return "", fmt.Errorf("unsafe asset name")
	}
	if verify(path, a) {
		fmt.Fprintf(c.Progress, "Using saved verified %s\n", a.Name)
		return path, nil
	}
	for attempt := 1; attempt <= 3; attempt++ {
		fmt.Fprintf(c.Progress, "Downloading %s (%.1f MB; attempt %d/3)…\n", a.Name, float64(a.Size)/(1<<20), attempt)
		resp, err := c.request(ctx, fmt.Sprintf("releases/assets/%d", a.ID), "application/octet-stream")
		if err != nil {
			return "", err
		}
		f, err := os.CreateTemp(dir, ".download-*")
		if err != nil {
			resp.Body.Close()
			return "", fmt.Errorf("cannot save download; check free space and folder permissions")
		}
		temp := f.Name()
		h := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(f, h, &downloadProgress{out: c.Progress, total: a.Size}), io.LimitReader(resp.Body, a.Size+1))
		resp.Body.Close()
		closeErr := f.Close()
		good := copyErr == nil && closeErr == nil && n == a.Size && hex.EncodeToString(h.Sum(nil)) == strings.TrimPrefix(a.Digest, "sha256:")
		if good {
			if err = replaceFile(temp, path); err == nil {
				return path, nil
			}
			os.Remove(temp)
			return "", fmt.Errorf("cannot save verified download; check free space, folder permissions and whether another application has the file open")
		}
		os.Remove(temp)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if copyErr == nil && n == a.Size {
			return "", fmt.Errorf("integrity verification failed for %s; no files were run. Retry; contact the publisher if it persists", a.Name)
		}
		fmt.Fprintln(c.Progress, "Transfer incomplete; retrying from the beginning…")
	}
	return "", fmt.Errorf("download remained incomplete. Check free space and connection, then retry; saved verified files are reusable")
}

// Report bytes received during larger downloads without printing signed URLs.
type downloadProgress struct {
	out                       io.Writer
	total, received, reported int64
}

func (p *downloadProgress) Write(data []byte) (int, error) {
	p.received += int64(len(data))
	if p.received-p.reported >= 8<<20 || p.received == p.total {
		fmt.Fprintf(p.out, "Received %.1f / %.1f MB…\n", float64(p.received)/(1<<20), float64(p.total)/(1<<20))
		p.reported = p.received
	}
	return len(data), nil
}
