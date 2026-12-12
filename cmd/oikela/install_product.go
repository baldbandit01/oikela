//go:build !windows && !oikela_lab

package main

import (
	"context"
	"errors"
)

var errLabInstaller = errors.New("this installer command is available only in the development lab build")

func runInstaller(context.Context, []string) error { return errLabInstaller }

func runInstallerHost(context.Context, []string) error { return errLabInstaller }

func runProviderInstallJob(context.Context) error { return errLabInstaller }
