package resident

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const claimFile = "administrator-claim.json"

//go:embed claim.html
var claimHTML string
var claimPage = template.Must(template.New("claim").Parse(claimHTML + guidedHTML))

//go:embed claim.css
var claimCSS []byte

//go:embed direction-d.css
var directionDCSS []byte

type claimRecord struct {
	Digest  string
	Expires time.Time
}

func claimLock(dir string) (*os.File, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, fmt.Errorf("use a private controller state directory owned by the service account")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "claim.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	if info, err := lock.Stat(); err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		lock.Close()
		return nil, fmt.Errorf("invalid administrator claim lock")
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

func claimDigest(code string) string {
	digest := sha256.Sum256([]byte(code))
	return hex.EncodeToString(digest[:])
}

var errClaimCodeInvalid = errors.New("claim code is invalid or expired")

// PrepareClaim renews a browser claim only while no administrator exists.
func PrepareClaim(dir string) (string, error) {
	lock, err := claimLock(dir)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	c := Controller{dir: dir}
	if _, err := c.recoveryVerifier(); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return "", err
		}
		return "", nil
	}
	var random [16]byte
	_, err = rand.Read(random[:])
	if err != nil {
		return "", err
	}
	code := hex.EncodeToString(random[:])
	data, err := json.Marshal(claimRecord{Digest: claimDigest(code), Expires: time.Now().Add(15 * time.Minute)})
	if err != nil {
		return "", err
	}
	if err := atomicWrite(filepath.Join(dir, claimFile), data); err != nil {
		return "", err
	}
	return code, nil
}

func (c *Controller) claimAdministrator(code string) (string, error) {
	lock, err := claimLock(c.dir)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if _, err := c.recoveryVerifier(); !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("the controller already has an administrator or its state requires recovery")
	}
	var record claimRecord
	if err := readPrivateJSON(c.dir, claimFile, &record); err != nil {
		return "", err
	}
	if (len(code) != 32 && len(code) != 64) || !time.Now().Before(record.Expires) || !equal(record.Digest, claimDigest(code)) {
		return "", errClaimCodeInvalid
	}
	password, err := c.InitializeRecovery()
	if err != nil {
		return "", err
	}
	// The administrator verifier prevents replay even if removal fails.
	_ = os.Remove(filepath.Join(c.dir, claimFile))
	return password, nil
}

func (c *Controller) serveClaim(w http.ResponseWriter, r *http.Request, host string, access *identityAccess) {
	model := struct {
		Error, Password, Host string
		CodeError             bool
	}{Host: host}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if r.Header.Get("Origin") != "http://"+host {
			model.Error = "This request could not be verified. Open the claim URL from your enrollment terminal and try again."
			w.WriteHeader(http.StatusForbidden)
			break
		}
		if err := r.ParseForm(); err != nil {
			model.Error = "Oikela could not read the form. Reload this page and enter the code again."
			w.WriteHeader(http.StatusBadRequest)
			break
		}
		password, err := c.claimAdministrator(strings.TrimSpace(r.PostForm.Get("code")))
		if err != nil {
			model.CodeError = errors.Is(err, errClaimCodeInvalid)
			if model.CodeError {
				model.Error = "The claim code is invalid or expired. Check it or run enrollment again for a new one."
			} else {
				model.Error = "Oikela couldn't complete Claim. Reload once. If it still fails, return to Setup on the computer that started this installation and check its status."
			}
			w.WriteHeader(http.StatusForbidden)
		} else {
			model.Password = password
			if err := access.signIn(w, "local recovery"); err != nil {
				model.Error = "Your installation is claimed, but the setup session could not open. Save the password below and use it to reconnect."
			}
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	_ = claimPage.Execute(w, model)
}
