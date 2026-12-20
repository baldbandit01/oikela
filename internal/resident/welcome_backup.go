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

// Completed-home pages must never assume that a successful setup still
// means the latest backup is current.
func (v providerView) completedHeader(summary welcomeBackup) homeHeader {
	header := homeHeader{Name: v.State.HomePreparation.Plan.Home.Name, Status: "ready"}
	if summary.Attention || v.State.HomeCertificateIssue != "" {
		header.Status = "attention"
	}
	return header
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

func (h householdProtection) hasReceipt() bool {
	return h.Receipt.SnapshotID != "" && h.Receipt.SHA256 != "" && !h.VerifiedAt.IsZero()
}

// Do not infer the selected copy's contents from the next scheduled job.
func (s providerState) receiptDescription(h *householdProtection) (string, bool) {
	const core = "This copy includes your sign-in data and home settings."
	switch s.verifiedScope(h) {
	case legacyPhotosArchive, coreWithPhotosArchive:
		return core + " It also includes Photos.", false
	case coreOnlyArchive:
		if s.HomePhotos != nil {
			return core + " This copy excludes Photos.", true
		}
		return core, false
	default:
		text := "We can’t confirm what this copy contains."
		if s.HomePhotos != nil || !s.HomePreparation.Plan.CoreOnly {
			text += " Photos coverage is unconfirmed."
		}
		return text, true
	}
}

func (v providerView) welcomeBackup(now time.Time) welcomeBackup {
	s := v.State
	h := s.selectedProtection()
	var result welcomeBackup
	if !h.hasReceipt() {
		return welcomeBackup{Notice: "The backup receipt is incomplete. Check protection before relying on this copy.", Attention: true}
	}
	photos := s.HomePhotos
	result.Scope, result.Attention = s.receiptDescription(h)
	if result.Attention {
		result.Scope += " Check protection before relying on it."
	} else if photos == nil && s.verifiedScope(h) == coreOnlyArchive {
		result.Scope += " Photos is optional and isn’t included."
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
