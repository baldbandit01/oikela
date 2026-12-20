//go:build !windows && !oikela_management_research

package main

import (
	"strings"
	"testing"
)

func TestDefaultBuildExcludesManagementExperiment(t *testing.T) {
	if serveManagementExperiment != nil || chooseManagementExperiment != nil || recoverBrowserExperiment != nil {
		t.Fatal("research management registered in the default executable")
	}
	for _, action := range []string{"serve-management", "management-access", "recover-browser"} {
		err := runResident(t.Context(), []string{"--state", t.TempDir(), action})
		if err == nil || !strings.Contains(err.Error(), "requires an isolated research build") {
			t.Errorf("default executable did not reject %s as research-only: %v", action, err)
		}
	}
}
