package resident

import (
	"errors"
	"fmt"
	"time"

	"oikela/internal/backup"
)

// Bound the entire producer, never the potentially much later readback.
// A zero bound is legacy or interrupted evidence, not a recovery date.
type captureWindow struct {
	Start, End time.Time
}

func (w captureWindow) known(checked time.Time) bool {
	return !w.Start.IsZero() && !w.End.Before(w.Start) && !checked.Before(w.End)
}

func (p *providerControl) recordWindow(id string, w captureWindow) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := &p.state
	switch {
	case id == "":
		return fmt.Errorf("missing capture identity")
	case s.HomeProtection != nil && s.HomeProtection.CaptureID == id && s.HomeProtection.Status == "running":
		s.HomeProtection.Pending = w
	case s.HomePhotos != nil && s.HomePhotos.CaptureID == id && s.HomePhotos.Status == "running":
		s.HomePhotos.Window = w
	case s.HomePreparation != nil && s.HomePreparation.CaptureID == id && s.HomePreparation.Status == "running":
		s.HomePreparation.Window = w
	default:
		return fmt.Errorf("household capture is no longer active")
	}
	return p.save()
}

func verifiedProtection(r backup.Receipt, w captureWindow, now time.Time) *householdProtection {
	next := now
	if w.known(now) {
		next = w.Start.Add(householdBackupInterval)
	}
	return &householdProtection{Receipt: r, Window: w, VerifiedAt: now, NextAt: next, Status: "verified"}
}

func (h householdProtection) Due() bool {
	deadline := h.Window.Start.Add(householdBackupInterval)
	return !h.Window.known(h.VerifiedAt) || !deadline.After(time.Now()) || !deadline.After(h.VerifiedAt)
}

func (h householdProtection) Coverage() string {
	if !h.Window.known(h.VerifiedAt) {
		return "Capture time unknown. A fresh backup is due."
	}
	const format = "2 Jan 2006, 15:04:05 UTC"
	return "Captured between " + h.Window.Start.UTC().Format(format) + " and " + h.Window.End.UTC().Format(format) + "."
}

type backupAttempt struct {
	id      string
	profile householdArchiveProfile
}

// Called with p.mu held. A failed rename or directory sync leaves the
// on-disk outcome uncertain. Keep the last selected receipt in memory until
// openProvider reconciles the saved operation. p.save blocks further starts.
func (p *providerControl) saveBackupProgress(previous householdProtection) error {
	if err := p.save(); err != nil {
		previous.Status = "interrupted"
		previous.Detail = "Reopen the controller to check which backup was saved."
		*p.state.HomeProtection = previous
		return err
	}
	return nil
}

func (p *providerControl) finishBackup(attempt *backupAttempt, r backup.Receipt, err error, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.state.HomeProtection
	if h == nil || h.Status != "running" || attempt == nil || p.attempt != attempt || h.CaptureID != attempt.id {
		return
	}
	previous := *h
	p.attempt = nil
	p.running = false
	if err == nil {
		*h = *verifiedProtection(r, h.Pending, now)
		h.VerifiedProfile = attempt.profile
	} else {
		h.Status, h.Detail, h.NextAt = "interrupted", err.Error(), now.Add(householdBackupRetry)
		if errors.Is(err, errInvalidHouseholdArchive) {
			h.CaptureID, h.Pending = "", captureWindow{}
		}
	}
	_ = p.saveBackupProgress(previous)
}
