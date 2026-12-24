//go:build linux

package managedhome

import (
	"context"
	"path/filepath"
	"testing"
)

func TestDriverRefreshFileJournalSurvivesInterruptedRestart(t *testing.T) {
	for _, scenario := range []string{"lost reply", "driver absent", "readiness lost"} {
		t.Run(scenario, func(t *testing.T) {
			plan, agent, _ := driverRefreshFixture(t)
			directory := filepath.Join(t.TempDir(), "operation")
			store := &FileDurableOperationStore{Dir: directory}
			switch scenario {
			case "lost reply":
				agent.lostReply = true
			case "driver absent":
				agent.noDriverAfter = true
			case "readiness lost":
				agent.failReadyAfterRestart = true
			}
			if err := ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, store); err == nil || agent.restarts != 1 {
				t.Fatal("interruption did not preserve one restart request")
			}
			// A new store instance simulates reopening the durable record after
			// losing the process that initiated the service restart.
			reopened := &FileDurableOperationStore{Dir: directory}
			unlock, err := reopened.LockExisting()
			if err != nil {
				t.Fatal(err)
			}
			record, err := reopened.Load()
			unlock()
			if err != nil || record.Phase != "restart-requested" || record.Digest == "" {
				t.Fatalf("durable restart request was lost: %+v, %v", record, err)
			}
			if scenario == "readiness lost" {
				agent.failReadyAfterRestart = false
			}
			err = ApplyComputeDriverRefresh(context.Background(), plan, plan.Digest, agent, reopened)
			if scenario == "driver absent" {
				if err == nil || agent.restarts != 1 {
					t.Fatal("uncertain restart was repeated")
				}
			} else if err != nil || agent.restarts != 1 {
				t.Fatalf("completed effect did not reconcile without a second restart: %v", err)
			}
			unlock, err = reopened.LockExisting()
			if err != nil {
				t.Fatal(err)
			}
			record, err = reopened.Load()
			unlock()
			want := "done"
			if scenario == "driver absent" {
				want = "restart-requested"
			}
			if err != nil || record.Phase != want {
				t.Fatalf("reopened journal has phase %q, want %q: %v", record.Phase, want, err)
			}
		})
	}
}
