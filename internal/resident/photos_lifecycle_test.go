package resident

import (
	"strings"
	"testing"
)

func TestPhotosLifecyclePreservesCoreOnRestart(t *testing.T) {
	for _, phase := range []string{"install", "backup"} {
		t.Run(phase, func(t *testing.T) {
			p, _ := syntheticHome(t, false)
			home := p.state.HomePreparation
			review := photosReview(home)
			if review == "" {
				t.Fatal("missing initial Photos review")
			}
			op := &homePhotosOperation{Review: review, Phase: phase, Status: "running"}
			if phase == "backup" {
				op.CaptureID = strings.Repeat("a", 24)
			}
			p.state.HomePhotos = op
			p.state.HomeProtection = verifiedProtection(home.Receipt, home.Window, home.BackupVerifiedAt)
			if err := p.save(); err != nil {
				t.Fatal(err)
			}
			next := restartHome(t, p)
			resumed := next.state.HomePhotos
			core := next.state.HomePreparation
			if !core.complete() || photosReview(core) != review || core.Receipt != home.Receipt || next.state.HomeProtection.Receipt != home.Receipt {
				t.Fatal("optional interruption changed core readiness or protection")
			}
			if resumed == nil || resumed.Review != review || resumed.Status != "interrupted" || resumed.Phase != phase || resumed.CaptureID != op.CaptureID {
				t.Fatal("lost Photos operation on restart")
			}
			changed := *core
			changed.Plan.WorkloadDigest = "replacement"
			if photosReview(&changed) == review {
				t.Fatal("different workload retained the previous approval")
			}
			changed.Status = "interrupted"
			if photosReview(&changed) != "" {
				t.Fatal("incomplete home permitted Photos review")
			}
		})
	}
}
