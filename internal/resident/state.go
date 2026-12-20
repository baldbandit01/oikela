// Package resident provides the controller's local administrator and managed workflows.
package resident

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

func contents(mode string) string {
	return "Oikela disposable reference workload, " + mode + "\n"
}

func validMode(mode string) bool { return mode == "version 1" || mode == "version 2" }

type Config struct {
	Schema int    `json:"schema"`
	Mode   string `json:"mode"`
}

type Operation struct {
	ID     string    `json:"id"`
	Action string    `json:"action"`
	Status string    `json:"status"`
	At     time.Time `json:"at"`
	Detail string    `json:"detail"`
}
type State struct {
	Schema     int         `json:"schema"`
	Mode       string      `json:"mode"`
	Managed    bool        `json:"managed"`
	Operations []Operation `json:"operations"`
}
type View struct {
	State    State  `json:"state"`
	Observed string `json:"observed"`
	CanRetry bool   `json:"can_retry"`
}
type Controller struct {
	mu        sync.Mutex
	dir       string
	lock      *os.File
	state     State
	uncertain bool
}

// Reconciliation may rewrite the file immediately. Require exactly the
// fields this writer emits so an older reader cannot silently discard data.
// Ordinary struct unmarshalling accepts duplicate names and case variants.
func readStateObject(dec *json.Decoder, fields map[string]any) bool {
	start, err := dec.Token()
	if err != nil || start != json.Delim('{') {
		return false
	}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || fields[name] == nil {
			return false
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil || bytes.Equal(value, []byte("null")) ||
			json.Unmarshal(value, fields[name]) != nil {
			return false
		}
		delete(fields, name)
	}
	end, err := dec.Token()
	return err == nil && end == json.Delim('}') && len(fields) == 0
}

func decodeControllerState(data []byte) (State, error) {
	var state State
	var operations []json.RawMessage
	invalid := errors.New("invalid or unsupported state")
	dec := json.NewDecoder(bytes.NewReader(data))
	if !readStateObject(dec, map[string]any{
		"schema": &state.Schema, "mode": &state.Mode,
		"managed": &state.Managed, "operations": &operations,
	}) || state.Schema != 1 || !validMode(state.Mode) {
		return State{}, invalid
	}
	if _, err := dec.Token(); err != io.EOF {
		return State{}, invalid
	}
	state.Operations = make([]Operation, len(operations))
	for i, raw := range operations {
		op := &state.Operations[i]
		if !readStateObject(json.NewDecoder(bytes.NewReader(raw)), map[string]any{
			"id": &op.ID, "action": &op.Action, "status": &op.Status,
			"at": &op.At, "detail": &op.Detail,
		}) {
			return State{}, invalid
		}
	}
	return state, nil
}

// Open requires a dedicated private directory; the advisory lock prevents two
// controller processes from writing this experimental store concurrently.
func Open(dir string) (*Controller, error) {
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 {
		return nil, fmt.Errorf("use a dedicated 0700 directory")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("controller already open: %w", err)
	}
	c := &Controller{dir: dir, lock: lock, state: State{Schema: 1, Mode: "version 1", Operations: []Operation{}}}
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err == nil {
		if c.state, err = decodeControllerState(b); err != nil {
			c.Close()
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		c.Close()
		return nil, err
	}
	// Ambiguous operations are never replayed automatically. Preserve intent and
	// record the actual readback for explicit recovery.
	next := c.state
	next.Operations = append([]Operation{}, c.state.Operations...)
	changed := false
	for i := range next.Operations {
		if next.Operations[i].Status == "running" {
			next.Operations[i].Status = "interrupted"
			next.Operations[i].Detail = "Restarted; observed " + c.observe() + ". Review before recovery."
			changed = true
		}
	}
	if changed {
		if err = c.save(next); err != nil {
			c.Close()
			return nil, err
		}
	}
	return c, nil
}
func (c *Controller) Close() error   { return c.lock.Close() }
func (c *Controller) target() string { return filepath.Join(c.dir, "reference-workload.txt") }
func (c *Controller) observe() string {
	info, err := os.Lstat(c.target())
	if errors.Is(err, os.ErrNotExist) {
		return "absent"
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return "unreadable"
	}
	f, err := os.OpenFile(c.target(), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "unreadable"
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() {
		return "unreadable"
	}
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil {
		return "unreadable"
	}
	for _, mode := range []string{"version 1", "version 2"} {
		if string(b) == contents(mode) {
			return mode
		}
	}
	return "different"
}
func (c *Controller) View() View {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.state
	s.Operations = append([]Operation{}, s.Operations...)
	observed := c.observe()
	return View{s, observed, !c.uncertain && !s.Managed && observed == "absent" && retryable(s)}
}
func atomicWrite(path string, b []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(b); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func (c *Controller) save(s State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(c.dir, "state.json"), b); err != nil {
		c.uncertain = true
		return err
	}
	c.state = s
	return nil
}

func retryable(s State) bool {
	if len(s.Operations) == 0 {
		return false
	}
	last := s.Operations[len(s.Operations)-1]
	return (last.Action == "create" || last.Action == "recover") &&
		(last.Status == "interrupted" || last.Status == "failed")
}

// InitializeRecovery creates a high entropy local credential and stores only
// its verifier. Exclusive creation prevents accidental credential replacement.
func (c *Controller) InitializeRecovery() (string, error) {
	password, err := secret()
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(password))
	f, err := os.CreateTemp(c.dir, ".recovery-")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString(hex.EncodeToString(digest[:]))
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return "", err
	}
	if err := os.Link(f.Name(), filepath.Join(c.dir, "recovery.sha256")); err != nil {
		return "", err
	}
	dir, err := os.Open(c.dir)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return "", err
	}
	return password, nil
}

func (c *Controller) recoveryVerifier() (string, error) {
	f, err := os.OpenFile(filepath.Join(c.dir, "recovery.sha256"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("initialize local recovery with init-recovery: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || (info.Size() < 64 || info.Size() > 256) {
		return "", fmt.Errorf("invalid recovery verifier file")
	}
	b, err := io.ReadAll(io.LimitReader(f, 257))
	if err != nil {
		return "", err
	}
	value := string(b)
	if len(value) == 64 {
		if _, err := hex.DecodeString(value); err == nil {
			return value, nil
		}
	} else if _, _, valid := recoveryHashParts(value); valid {
		return value, nil
	}
	return "", fmt.Errorf("invalid recovery verifier")
}

func (c *Controller) Export() (Config, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.uncertain || !c.state.Managed {
		return Config{}, fmt.Errorf("no confirmed managed configuration to export")
	}
	return Config{Schema: 1, Mode: c.state.Mode}, nil
}

func (c *Controller) RestoreConfig(config Config) (Operation, error) {
	if config.Schema != 1 || !validMode(config.Mode) {
		return Operation{}, fmt.Errorf("unsupported configuration export")
	}
	return c.act("restore-config", config.Mode)
}

// Act is the shared workflow for CLI and HTTP. The reviewed value is required
// for changes to a known drifted setting.
func (c *Controller) Act(action, reviewed string) (Operation, error) {
	return c.act(action, reviewed)
}

func (c *Controller) act(action, reviewed string) (Operation, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.uncertain {
		return Operation{}, fmt.Errorf("state write uncertain; restart and reconcile")
	}
	observed := c.observe()
	managed := c.state.Managed
	switch action {
	case "create", "restore-config":
		if managed || observed != "absent" || retryable(c.state) {
			return Operation{}, fmt.Errorf("creation requires an absent workload and no pending creation recovery")
		}
		if action == "restore-config" && len(c.state.Operations) != 0 {
			return Operation{}, fmt.Errorf("restore configuration requires a clean controller")
		}
	case "detach":
		if !managed {
			return Operation{}, fmt.Errorf("nothing managed to detach")
		}
	case "recover":
		if managed || observed != "absent" || !retryable(c.state) {
			return Operation{}, fmt.Errorf("retry requires interrupted creation and an absent workload")
		}
	case "adopt", "restore":
		if !managed || !validMode(observed) || observed != reviewed || observed == c.state.Mode {
			return Operation{}, fmt.Errorf("review the current supported setting before changing it")
		}
	default:
		return Operation{}, fmt.Errorf("unknown action")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Operation{}, err
	}
	op := Operation{hex.EncodeToString(id[:]), action, "running", time.Now().UTC(), "Intent persisted before change"}
	next := c.state
	next.Operations = append(append([]Operation{}, next.Operations...), op)
	if err := c.save(next); err != nil {
		return Operation{}, err
	}
	var err error
	switch action {
	case "detach":
		next.Managed = false
	case "adopt":
		if c.observe() != reviewed {
			err = fmt.Errorf("workload changed after review")
		} else {
			next.Mode = reviewed
		}
	case "restore":
		if c.observe() != reviewed {
			err = fmt.Errorf("workload changed after review")
		} else if err = atomicWrite(c.target(), []byte(contents(next.Mode))); err == nil && c.observe() != next.Mode {
			err = fmt.Errorf("restored setting did not match")
		}
	default:
		if action == "restore-config" {
			next.Mode = reviewed
		}
		// O_EXCL preserves preexisting state even when it appears after review.
		var f *os.File
		f, err = os.OpenFile(c.target(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err == nil {
			_, err = f.WriteString(contents(next.Mode))
			if err == nil {
				err = f.Sync()
			}
			closeErr := f.Close()
			if err == nil {
				err = closeErr
			}
			if err == nil && c.observe() != next.Mode {
				err = fmt.Errorf("readback did not match")
			}
		}
		if err == nil {
			next.Managed = true
		}
	}
	op.Status = "succeeded"
	op.Detail = "Observed " + c.observe()
	if err != nil {
		op.Status = "failed"
		op.Detail = "Change not confirmed; inspect existing workload"
		next.Managed = managed
		next.Mode = c.state.Mode
	}
	next.Operations = append([]Operation(nil), next.Operations...)
	next.Operations[len(next.Operations)-1] = op
	if saveErr := c.save(next); saveErr != nil {
		return op, fmt.Errorf("outcome not persisted; restart and reconcile: %w", saveErr)
	}
	return op, err
}
