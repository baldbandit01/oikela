// Package backup integrates a separately operated Kopia repository provider.
package backup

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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	Version       = "0.23.1"
	archiveURL    = "https://github.com/kopia/kopia/releases/download/v" + Version + "/kopia-" + Version + "-linux-x64.tar.gz"
	archiveDigest = "416d0f84a3dbb321a8b2d8f0997b1a0a6e915babe79ee76fa6e4d2bd1e1c5178"
	binaryDigest  = "e306c3d48b47756912928738241baffe68d1a8a16ab804ab3fbabd725a61df7f"
	archiveEntry  = "kopia-" + Version + "-linux-x64/kopia"
	archiveSize   = 17002767
)

var accountLabel = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,62}$`)
var operationID = regexp.MustCompile(`^[a-f0-9]{24}$`)

// MountedDestination identifies a filesystem already attached to the
// controller. A distinct mount does not establish a physical failure domain.
type MountedDestination struct {
	Path, Source, Filesystem, Device, Root string
}

type Binding struct {
	URL, Fingerprint, Username, Hostname, Password string
	Mount                                          *MountedDestination `json:",omitempty"`
	RepositoryID                                   string              `json:",omitempty"`
}

func NewMountedBinding(destination MountedDestination, id, password string) (Binding, error) {
	if !operationID.MatchString(id) || len(password) < 16 || len(password) > 1024 || strings.ContainsRune(password, 0) {
		return Binding{}, fmt.Errorf("choose a backup password of at least 16 characters and keep it independently")
	}
	return Binding{Mount: &destination, RepositoryID: id, Password: password}, nil
}

func (b Binding) Destination() string {
	if b.Mount != nil {
		return b.Mount.Path
	}
	return b.URL
}

func NewBinding(address, fingerprint, username, hostname, password string) (Binding, error) {
	endpoint, err := backupEndpoint(strings.TrimSpace(address))
	if err != nil {
		return Binding{}, err
	}
	fingerprint = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(fingerprint), ":", ""))
	decoded, err := hex.DecodeString(fingerprint)
	if err != nil || len(decoded) != sha256.Size {
		return Binding{}, fmt.Errorf("enter the trusted SHA-256 certificate fingerprint from your backup server")
	}
	username, hostname = strings.TrimSpace(username), strings.TrimSpace(hostname)
	if !accountLabel.MatchString(username) || !accountLabel.MatchString(hostname) ||
		len(password) < 12 || len(password) > 1024 || strings.ContainsRune(password, 0) {
		return Binding{}, fmt.Errorf("enter the delegated backup account and its password")
	}
	return Binding{URL: "https://" + endpoint.Host, Fingerprint: fingerprint, Username: username, Hostname: hostname, Password: password}, nil
}

func digestMatches(path, expected string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return false
	}
	return hex.EncodeToString(hash.Sum(nil)) == expected
}

// EnsureBinary installs only the reviewed AMD64 executable from the exact
// publisher archive. A cached executable is checked before every use.
func EnsureBinary(ctx context.Context, directory string) (string, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return "", fmt.Errorf("the current backup integration requires a Linux AMD64 controller")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(directory, "kopia-"+Version)
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0700 || !digestMatches(path, binaryDigest) {
			return "", fmt.Errorf("the cached backup executable did not pass integrity verification")
		}
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	client := &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Hostname()
		if len(via) > 5 || req.URL.Scheme != "https" || (host != "github.com" && host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com") {
			return fmt.Errorf("unexpected backup artifact redirect")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, archiveURL, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not reach the backup publisher")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("backup publisher returned an unavailable artifact")
	}
	archive, err := io.ReadAll(io.LimitReader(res.Body, archiveSize+1))
	sum := sha256.Sum256(archive)
	if err != nil || len(archive) != archiveSize || hex.EncodeToString(sum[:]) != archiveDigest {
		return "", fmt.Errorf("the backup archive failed integrity verification")
	}
	compressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", err
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	for {
		header, err := reader.Next()
		if err != nil {
			return "", fmt.Errorf("the backup archive did not contain its verified executable")
		}
		if header.Name != archiveEntry {
			continue
		}
		if header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > 100<<20 {
			return "", fmt.Errorf("unexpected backup executable in the archive")
		}
		file, err := os.CreateTemp(directory, ".kopia-")
		if err != nil {
			return "", err
		}
		defer os.Remove(file.Name())
		_, copyErr := io.Copy(file, reader)
		syncErr, closeErr := file.Sync(), file.Close()
		if copyErr != nil || syncErr != nil || closeErr != nil || !digestMatches(file.Name(), binaryDigest) {
			return "", fmt.Errorf("the extracted backup executable failed integrity verification")
		}
		if err := os.Chmod(file.Name(), 0700); err != nil {
			return "", err
		}
		return path, os.Rename(file.Name(), path)
	}
}

type Client struct {
	binary, directory, config string
	binding                   Binding
	repository                *os.File
}

func NewClient(binary, directory string, binding Binding) (Client, error) {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return Client{}, err
	}
	client := Client{binary: binary, directory: directory, config: filepath.Join(directory, "repository.config"), binding: binding}
	if binding.Mount != nil {
		repository, err := openMountRepository(binding, false)
		if err != nil {
			return Client{}, err
		}
		client.repository = repository
	}
	return client, nil
}

// PrepareMountedRepository is called only after the destination and operation
// have been durably reviewed. Routine backup/recovery opens the existing
// repository and must never recreate it on an absent or replacement mount.
func PrepareMountedRepository(binding Binding) error {
	repository, err := openMountRepository(binding, true)
	if err != nil {
		return err
	}
	return repository.Close()
}

func (c *Client) Close() error {
	if c.repository == nil {
		return nil
	}
	err := c.repository.Close()
	c.repository = nil
	return err
}

func (c Client) command(ctx context.Context, args ...string) *exec.Cmd {
	flags := []string{"--config-file=" + c.config, "--no-use-keyring", "--no-persist-credentials", "--disable-file-logging", "--no-progress"}
	cmd := exec.CommandContext(ctx, c.binary, append(flags, args...)...)
	if c.repository != nil {
		// Kopia stores the fixed inherited descriptor path rather than the
		// user-visible mount point, which might disappear between commands.
		cmd.ExtraFiles = []*os.File{c.repository}
	}
	cmd.Env = append(os.Environ(), "KOPIA_PASSWORD="+c.binding.Password,
		"XDG_CACHE_HOME="+filepath.Join(c.directory, "cache"), "XDG_CONFIG_HOME="+filepath.Join(c.directory, "configuration"),
		"KOPIA_LOG_DIR="+filepath.Join(c.directory, "logs"))
	return cmd
}

func (c Client) run(ctx context.Context, args ...string) ([]byte, error) {
	output, err := c.command(ctx, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("the backup provider did not confirm the requested %s operation", args[0])
	}
	return output, nil
}

func (c Client) Connect(ctx context.Context) error {
	if info, err := os.Lstat(c.config); err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return fmt.Errorf("the backup connection configuration requires recovery")
		}
		if c.repository != nil {
			raw, err := os.ReadFile(c.config)
			var config struct {
				Storage struct {
					Type   string
					Config struct{ Path string }
				}
			}
			if err != nil || json.Unmarshal(raw, &config) != nil || config.Storage.Type != "filesystem" || config.Storage.Config.Path != "/proc/self/fd/3" {
				return fmt.Errorf("the mounted backup configuration no longer matches the pinned filesystem")
			}
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if c.repository != nil {
		_, err := c.run(ctx, "repository", "connect", "filesystem", "--path=/proc/self/fd/3",
			"--no-check-for-updates", "--no-enable-actions", "--cache-directory="+filepath.Join(c.directory, "cache"))
		if err != nil {
			return fmt.Errorf("Oikela could not connect to the mounted encrypted backup repository")
		}
		return nil
	}
	_, err := c.run(ctx, "repository", "connect", "server", "--url="+c.binding.URL,
		"--server-cert-fingerprint="+c.binding.Fingerprint, "--override-username="+c.binding.Username,
		"--override-hostname="+c.binding.Hostname, "--no-check-for-updates", "--no-enable-actions",
		"--cache-directory="+filepath.Join(c.directory, "cache"))
	if err != nil {
		return fmt.Errorf("Oikela could not connect to the backup destination using the reviewed credentials and certificate")
	}
	return nil
}

// InitializeMounted creates an encrypted repository only if the reviewed
// operation has no existing repository configuration or format object.
func (c Client) InitializeMounted(ctx context.Context) error {
	if c.repository == nil {
		return fmt.Errorf("the selected backup filesystem is unavailable")
	}
	if _, err := os.Lstat(c.config); err == nil {
		return c.Connect(ctx)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	format := filepath.Join("/proc/self/fd", fmt.Sprint(c.repository.Fd()), "kopia.repository.f")
	if _, err := os.Lstat(format); err == nil {
		return c.Connect(ctx)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_, err := c.run(ctx, "repository", "create", "filesystem", "--path=/proc/self/fd/3",
		"--no-check-for-updates", "--no-enable-actions", "--cache-directory="+filepath.Join(c.directory, "cache"))
	return err
}

type snapshot struct {
	ID, Description string
	Source          struct{ Path string }
	RootEntry       struct {
		Object string `json:"obj"`
	}
}

func (c Client) findProof(ctx context.Context, source, description string) (*snapshot, error) {
	output, err := c.run(ctx, "snapshot", "list", source, "--json", "--show-identical")
	if err != nil {
		return nil, err
	}
	var list []snapshot
	if err := json.Unmarshal(output, &list); err != nil {
		return nil, fmt.Errorf("backup provider returned an unreadable snapshot list")
	}
	if len(list) == 0 {
		return nil, nil
	}
	if len(list) != 1 || list[0].Description != description || list[0].Source.Path != source ||
		list[0].ID == "" || list[0].RootEntry.Object == "" {
		return nil, fmt.Errorf("the backup verification path contains unexpected snapshots; reconcile before continuing")
	}
	return &list[0], nil
}

// VerifyDestination verifies write and restore of an operation-owned proof.
// Its unique source and description allow recovery after a lost create reply.
// The proof snapshot is kept as evidence until household protection is set up.
func (c Client) VerifyDestination(ctx context.Context, id, proof string) (string, error) {
	if !operationID.MatchString(id) || proof == "" {
		return "", fmt.Errorf("invalid backup verification operation")
	}
	if err := c.Connect(ctx); err != nil {
		return "", err
	}
	source := filepath.Join(c.directory, "proof-"+id)
	if err := os.MkdirAll(source, 0700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(source, "verification.txt"), []byte(proof), 0600); err != nil {
		return "", err
	}
	description := "Oikela backup destination verification " + id
	result, err := c.findProof(ctx, source, description)
	if err != nil {
		return "", err
	}
	if result == nil {
		if _, err := c.run(ctx, "snapshot", "create", source, "--description="+description, "--json", "--no-send-snapshot-report"); err != nil {
			return "", fmt.Errorf("backup verification may have been submitted; resume to check the recorded snapshot")
		}
		result, err = c.findProof(ctx, source, description)
		if err != nil || result == nil {
			return "", fmt.Errorf("the backup destination did not return the verification snapshot")
		}
	}
	restore, err := os.MkdirTemp(c.directory, "restore-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(restore)
	target := filepath.Join(restore, "proof")
	if _, err := c.run(ctx, "snapshot", "restore", result.RootEntry.Object, target,
		"--no-overwrite-files", "--no-overwrite-symlinks", "--no-overwrite-directories", "--no-ignore-permission-errors"); err != nil {
		return "", fmt.Errorf("Oikela could not restore the verification snapshot")
	}
	data, err := os.ReadFile(filepath.Join(target, "verification.txt"))
	if err != nil || !bytes.Equal(data, []byte(proof)) {
		return "", fmt.Errorf("the restored verification file did not match its original contents")
	}
	return result.ID, nil
}
