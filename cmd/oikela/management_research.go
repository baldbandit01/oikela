//go:build !windows && oikela_management_research

package main

import "oikela/internal/resident"

func init() {
	serveManagementExperiment = resident.ServeManagementResearch
	chooseManagementExperiment = resident.ChooseAndSaveManagementAccessResearch
	recoverBrowserExperiment = resident.RecoverBrowserResearch
}
