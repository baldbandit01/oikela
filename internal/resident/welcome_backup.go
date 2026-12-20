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

// Resolve only evidence for this exact receipt. Older records may have
// no explicit profile. Current app status and dates cannot reconstruct it.
func (s providerState) verifiedScope(h *householdProtection) householdArchiveProfile {
	profile := h.VerifiedProfile
	if op := s.HomePreparation; op != nil && op.Receipt.SnapshotID == h.Receipt.SnapshotID {
		if op.Receipt != h.Receipt || (profile != "" && profile != op.Plan.archiveProfile()) {
			return ""
		}
		profile = op.Plan.archiveProfile()
	}
	if photos := s.HomePhotos; photos != nil && photos.Receipt.SnapshotID == h.Receipt.SnapshotID {
		if photos.Receipt != h.Receipt || (profile != "" && profile != coreWithPhotosArchive) {
			return ""
		}
		profile = coreWithPhotosArchive
	}
	return profile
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
	var result welcomeBackup
	if h.Receipt.SnapshotID == "" || h.Receipt.SHA256 == "" || h.VerifiedAt.IsZero() {
		return welcomeBackup{Notice: "The backup receipt is incomplete. Check protection before relying on this copy.", Attention: true}
	}
	photos := s.HomePhotos
	switch s.verifiedScope(h) {
	case legacyPhotosArchive, coreWithPhotosArchive:
		result.Scope = "This copy includes your sign-in data and home settings. It also includes Photos."
	case coreOnlyArchive:
		result.Scope = "This copy includes your sign-in data and home settings."
		if photos == nil {
			result.Scope += " Photos is optional and isn’t included."
		} else {
			result.Attention = true
			result.Scope += " This copy excludes Photos. Check protection before relying on it."
		}
	default:
		result.Scope = "We can’t confirm what this copy contains. Photos coverage is unconfirmed. Check protection before relying on it."
		result.Attention = true
	}
	if photos != nil && (photos.Status != "ready" || photos.Phase != "complete") {
		result.Attention = true
		result.Scope += " Open Photos to check setup progress."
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
