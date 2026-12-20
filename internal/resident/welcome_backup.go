package resident

import (
	"fmt"
	"time"
)

// Use the same verified point for Welcome and the downloadable receipt.
// An unfinished capture may have its own pending window.
func (s providerState) selectedProtection() *householdProtection {
	if h := s.HomeProtection; h != nil && !h.VerifiedAt.IsZero() {
		return h
	}
	op := s.HomePreparation
	return verifiedProtection(op.Receipt, op.Window, op.BackupVerifiedAt)
}

type welcomeBackup struct {
	Age, Captured, Scope, Notice string
	Attention                    bool
}

func captureAge(elapsed time.Duration) string {
	if elapsed < time.Minute {
		return "less than a minute ago"
	}
	count, unit := int(elapsed/time.Minute), "minute"
	if elapsed >= 24*time.Hour {
		count, unit = int(elapsed/(24*time.Hour)), "day"
	} else if elapsed >= time.Hour {
		count, unit = int(elapsed/time.Hour), "hour"
	}
	if count != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s ago", count, unit)
}

func (v providerView) welcomeBackup(now time.Time) welcomeBackup {
	s := v.State
	h := s.selectedProtection()
	op := s.HomePreparation
	var result welcomeBackup
	if h.Receipt.SnapshotID == "" || h.Receipt.SHA256 == "" || h.VerifiedAt.IsZero() {
		return welcomeBackup{Notice: "The backup receipt is incomplete. Check protection before relying on this copy.", Attention: true}
	}
	result.Scope = "This copy includes your sign-in data and home settings."
	photos := s.HomePhotos
	switch {
	case !op.Plan.CoreOnly:
		result.Scope += " It also includes Photos."
	case photos == nil:
		result.Scope += " Photos is optional and isn’t included."
	case photos.Status != "ready" || photos.Phase != "complete":
		result.Attention = true
		result.Scope += " Photos isn’t covered yet. Open Photos to check progress."
	case h.Receipt.SnapshotID == op.Receipt.SnapshotID || photos.Receipt.SnapshotID == "" || photos.Receipt.SHA256 == "" ||
		(h.Receipt != photos.Receipt && (photos.Updated.IsZero() || !h.Window.Start.After(photos.Updated))):
		result.Scope += " Photos coverage is unconfirmed. Check protection before relying on it."
		result.Attention = true
	default:
		result.Scope += " It also includes Photos."
	}
	if h.Window.known(h.VerifiedAt) && !h.VerifiedAt.After(now) {
		result.Age = captureAge(now.Sub(h.Window.Start))
		result.Captured = h.Window.Start.UTC().Format("2 Jan 2006, 15:04 UTC")
	}
	switch {
	case v.SaveFailed:
		result.Notice = "Oikela couldn’t save progress. Check protection before using this backup."
	case s.HomeProtection != nil && s.HomeProtection.Status == "interrupted":
		result.Notice = "Backup interrupted. Check protection to retry. The previous copy is still selected."
	case s.HomeProtection != nil && s.HomeProtection.Status == "running":
		result.Notice = "A backup is running. You can leave this page. The previous copy is still selected."
	case result.Age == "" || !now.Before(h.Window.Start.Add(householdBackupInterval)):
		result.Notice = "A fresh backup is due. Choose “Check protection” to back up now."
	}
	result.Attention = result.Attention || result.Notice != ""
	return result
}
