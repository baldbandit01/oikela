//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"

	"fmt"
	"oikela/internal/operatorpreview"
	"oikela/internal/resident"
)

var releaseVersion = "development"

var serveManagementExperiment func(context.Context, *resident.Controller, io.Writer) error
var chooseManagementExperiment func(string, io.Reader, io.Writer) error
var recoverBrowserExperiment func(string, io.Reader, io.Writer) error

func runResident(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("resident", flag.ContinueOnError)
	dir := f.String("state", "", "dedicated private disposable state directory")
	port := f.Int("port", 18794, "local experimental controller port")
	brand := f.String("brand", "brand/dist", "approved brand assets")
	reviewed := f.String("reviewed", "", "observed setting reviewed for adopt or restore")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *dir == "" || f.NArg() != 1 {
		return fmt.Errorf("resident --state DIR status|serve|create|recover|adopt|restore|detach|export|restore-config|init-recovery")
	}
	switch f.Arg(0) {
	case "recover-browser":
		if recoverBrowserExperiment == nil {
			return fmt.Errorf("browser recovery experiment requires an isolated research build")
		}
		return recoverBrowserExperiment(*dir, os.Stdin, os.Stdout)
	case "management-access":
		if chooseManagementExperiment == nil {
			return fmt.Errorf("management experiment requires an isolated research build")
		}
		return chooseManagementExperiment(*dir, os.Stdin, os.Stdout)
	case "enroll-assigned-address":
		return resident.EnrollAssignedHomeAddress(*dir, os.Stdin)
	case "enroll-private-relay":
		return resident.EnrollPrivateRelay(*dir, os.Stdin)
	case "managed-workload-ssh":
		return resident.ProxyManagedWorkloadSSH(ctx, *dir, os.Stdin, os.Stdout)
	case "verify-running":
		return resident.VerifyRunningController(ctx, releaseVersion)
	case "refresh-idle":
		return resident.CheckRefreshIdle(*dir)
	case "refresh-http-200":
		return resident.CheckRefreshHTTP(ctx, *port, 200)
	case "refresh-http-303":
		return resident.CheckRefreshHTTP(ctx, *port, 303)
	}
	if f.Arg(0) == "version" {
		fmt.Println(releaseVersion)
		return nil
	}
	if f.Arg(0) == "apply-update" {
		return resident.ApplyControllerUpdate(ctx, *dir, releaseVersion)
	}
	if f.Arg(0) == "prepare-claim" {
		code, err := resident.PrepareClaim(*dir)
		if err == nil {
			fmt.Println(code)
		}
		return err
	}
	c, err := resident.Open(*dir)
	if err != nil {
		return err
	}
	defer c.Close()
	switch f.Arg(0) {
	case "serve-management":
		if serveManagementExperiment == nil {
			return fmt.Errorf("management experiment requires an isolated research build")
		}
		return serveManagementExperiment(ctx, c, os.Stdout)
	case "serve":
		return resident.Serve(ctx, c, *port, *brand, operatorpreview.Styles(), releaseVersion)
	case "init-recovery":
		password, err := c.InitializeRecovery()
		if err != nil {
			return err
		}
		fmt.Printf("Local admin recovery password (shown once): %s\n", password)
		return nil
	case "status":
		return printJSON(c.View())
	case "export":
		config, err := c.Export()
		if err != nil {
			return err
		}
		return printJSON(config)
	case "restore-config":
		input, err := io.ReadAll(io.LimitReader(os.Stdin, 4097))
		if err != nil {
			return err
		}
		if len(input) > 4096 {
			return fmt.Errorf("configuration export exceeds size limit")
		}
		var config resident.Config
		if err := json.Unmarshal(input, &config); err != nil {
			return err
		}
		op, err := c.RestoreConfig(config)
		if err != nil {
			return err
		}
		return printJSON(op)
	case "create", "recover", "detach", "adopt", "restore":
		op, err := c.Act(f.Arg(0), *reviewed)
		if err != nil {
			return err
		}
		return printJSON(op)
	default:
		return fmt.Errorf("unknown resident action")
	}
}
