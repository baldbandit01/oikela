package resident

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"

	"oikela/internal/proxmox"
)

const operatorDefaultsFile = "operator-defaults.json"

//go:embed operator-access.html
var operatorAccessHTML string
var operatorAccessPage = adminTemplate("operator-access", operatorAccessHTML)

type operatorDefaults struct {
	Username, PublicKey string
}

type operatorAccessView struct {
	Nav                              adminNav
	CSRF, Message, ControllerAccount string
	ControllerKey, ControllerError   string
	Defaults                         operatorDefaults
	Saved                            bool
}

const ownerKeyBegin = "# BEGIN OIKELA MANAGED OWNER KEY"
const ownerKeyEnd = "# END OIKELA MANAGED OWNER KEY"

func splitOwnerKey(contents string) (before, key, after string, err error) {
	lines := strings.Split(contents, "\n")
	begin, end := -1, -1
	for index, line := range lines {
		switch line {
		case ownerKeyBegin:
			if begin != -1 {
				return "", "", "", fmt.Errorf("multiple controller owner key blocks")
			}
			begin = index
		case ownerKeyEnd:
			if end != -1 {
				return "", "", "", fmt.Errorf("multiple controller owner key blocks")
			}
			end = index
		}
	}
	if begin == -1 && end == -1 {
		return contents, "", "", nil
	}
	if begin < 0 || end != begin+2 {
		return "", "", "", fmt.Errorf("invalid controller owner key block")
	}
	key, err = proxmox.OperatorPublicKey(lines[begin+1])
	return strings.Join(lines[:begin], "\n"), key, strings.Join(lines[end+1:], "\n"), err
}

func privateSSHDir(home string, create bool) (string, error) {
	dir := filepath.Join(home, ".ssh")
	if create {
		if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0022 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return "", fmt.Errorf("controller SSH directory must be owned by the controller account and protected from writes by others")
	}
	return dir, nil
}

func readAuthorizedKeys(dir string) (string, error) {
	file, err := os.OpenFile(filepath.Join(dir, "authorized_keys"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 ||
		info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || info.Size() > 128<<10 {
		return "", fmt.Errorf("controller authorized_keys is not a safe regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, (128<<10)+1))
	if err != nil || len(data) > 128<<10 {
		return "", fmt.Errorf("could not read the controller authorized_keys file")
	}
	return string(data), nil
}

func writeControllerOwnerKey(home, publicKey string) error {
	key, err := proxmox.OperatorPublicKey(publicKey)
	if err != nil {
		return err
	}
	dir, err := privateSSHDir(home, true)
	if err != nil {
		return err
	}
	contents, err := readAuthorizedKeys(dir)
	if err != nil {
		return err
	}
	before, _, after, err := splitOwnerKey(contents)
	if err != nil {
		return err
	}
	if before != "" && !strings.HasSuffix(before, "\n") {
		before += "\n"
	}
	updated := before + ownerKeyBegin + "\n" + key + "\n" + ownerKeyEnd + "\n" + after
	return atomicWrite(filepath.Join(dir, "authorized_keys"), []byte(updated))
}

func (c *Controller) controllerSSHHome() (string, string, error) {
	home, err := os.UserHomeDir()
	if err != nil || os.Geteuid() == 0 || c.dir != filepath.Join(home, ".local/share/oikela/controller/state") {
		return "", "", fmt.Errorf("controller SSH access is available on an enrolled, non-root controller guest")
	}
	account, err := user.Current()
	if err != nil || account.HomeDir != home {
		return "", "", fmt.Errorf("could not verify the controller service account")
	}
	return home, account.Username, nil
}

func (c *Controller) operatorAccess(w http.ResponseWriter, r *http.Request, host, csrf string, provider, browserSession bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	view := operatorAccessView{Nav: adminNav{"account", csrf, provider}, CSRF: csrf, Saved: r.URL.Query().Get("saved") == "1"}
	home, account, sshErr := c.controllerSSHHome()
	view.ControllerAccount = account
	if sshErr == nil {
		dir, err := privateSSHDir(home, false)
		if err == nil {
			var keys string
			keys, err = readAuthorizedKeys(dir)
			if err == nil {
				_, view.ControllerKey, _, err = splitOwnerKey(keys)
			}
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			sshErr = err
		}
	}
	if sshErr != nil {
		view.ControllerError = sshErr.Error()
	}
	if err := readPrivateJSON(c.dir, operatorDefaultsFile, &view.Defaults); err != nil {
		http.Error(w, "Operator defaults require recovery", http.StatusServiceUnavailable)
		return
	}
	status := http.StatusOK
	switch r.Method {
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if !browserSession || r.Header.Get("Origin") != controllerOrigin(host) ||
			r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
			http.Error(w, "Invalid operator access request", http.StatusForbidden)
			return
		}
		var err error
		switch r.PostForm.Get("action") {
		case "controller-key":
			if sshErr != nil {
				err = sshErr
			} else {
				err = writeControllerOwnerKey(home, r.PostForm.Get("controller_key"))
			}
		case "operator-defaults":
			name := strings.TrimSpace(r.PostForm.Get("operator"))
			key, keyErr := proxmox.OperatorPublicKey(r.PostForm.Get("public_key"))
			if !proxmox.NonRootOperator(name) {
				err = fmt.Errorf("enter a non-root username using lowercase letters, numbers, hyphens or underscores")
			} else if keyErr != nil {
				err = keyErr
			} else {
				data, encodeErr := json.Marshal(operatorDefaults{Username: name, PublicKey: key})
				if encodeErr != nil {
					err = encodeErr
				} else {
					err = atomicWrite(filepath.Join(c.dir, operatorDefaultsFile), data)
				}
			}
		default:
			err = fmt.Errorf("unknown operator access action")
		}
		if err == nil {
			http.Redirect(w, r, "/auth/ssh?saved=1", http.StatusSeeOther)
			return
		}
		view.Message = err.Error()
		status = http.StatusBadRequest
	case http.MethodGet:
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = operatorAccessPage.Execute(w, view)
}
