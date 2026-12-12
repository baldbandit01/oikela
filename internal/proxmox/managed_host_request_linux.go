//go:build linux

package proxmox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

const managedAuthorizationFile = "/etc/oikela-managed-network-authorization.json"

func decodeManagedHostRequest(input io.Reader) (ManagedHostRequest, error) {
	var request ManagedHostRequest
	data, err := io.ReadAll(io.LimitReader(input, 4097))
	if err != nil || len(data) > 4096 {
		return request, fmt.Errorf("invalid managed network request size")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return request, fmt.Errorf("invalid managed network request")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return request, fmt.Errorf("unexpected data after managed network request")
	}
	if request.Action != "apply" && request.Action != "status" && request.Action != "cancel" && request.Action != "confirm" {
		return request, fmt.Errorf("unsupported managed network request")
	}
	if _, err := PlanManagedSegment(request.Intent.Node, request.Intent.Operation, request.Intent.Allocation, nil, nil); err != nil {
		return request, err
	}
	if request.Intent.VMID < 100 || request.Intent.VMID > 999999999 {
		return request, fmt.Errorf("invalid reserved household workload number")
	}
	return request, nil
}

func loadManagedAuthorization(path string) (ManagedHostIntent, error) {
	var intent ManagedHostIntent
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 4096 {
		return intent, fmt.Errorf("the host installer has not provided a private managed network authorization")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return intent, err
	}
	if err := json.Unmarshal(data, &intent); err != nil {
		return intent, fmt.Errorf("invalid managed network authorization")
	}
	return intent, nil
}

func AuthorizeManagedHost(ctx context.Context, intent ManagedHostIntent) error {
	if intent.VMID < 100 || intent.VMID > 999999999 {
		return fmt.Errorf("invalid reserved household workload number")
	}
	if _, err := PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil); err != nil {
		return err
	}
	lock, err := openManagedJournal()
	if err != nil {
		return err
	}
	defer lock.Close()
	old, err := loadManagedAuthorization(managedAuthorizationFile)
	if err == nil {
		if old == intent {
			return nil
		}
		return fmt.Errorf("review and revoke the previous managed network authorization before replacing it")
	}
	if _, err := ReviewManagedHost(ctx, intent.Node, intent.Operation, intent.Allocation); err != nil {
		return err
	}
	if err := requireVacantManagedVM(ctx, hostCommand, intent.VMID); err != nil {
		return err
	}
	data, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	// Exclusive creation preserves prior authorization even if it was
	// malformed or the installer was interrupted.
	file, err := os.OpenFile(managedAuthorizationFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	syncErr := file.Sync()
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return err
	}
	dir, err := os.Open("/etc")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// RevokeManagedHost removes an exact authorization only if its operation
// never started or its rollback has completed.
func RevokeManagedHost(intent ManagedHostIntent) error {
	lock, err := openManagedJournal()
	if err != nil {
		return err
	}
	defer lock.Close()
	authorized, err := loadManagedAuthorization(managedAuthorizationFile)
	if err != nil {
		return err
	}
	if authorized != intent {
		return fmt.Errorf("revocation differs from the recorded host authorization")
	}
	record, err := loadManagedRecord("operation.json")
	if err != nil {
		return err
	}
	if record.Phase != "" && record.Phase != "rolled-back" {
		return fmt.Errorf("finish managed network recovery before revocation")
	}
	if err := os.Remove(managedAuthorizationFile); err != nil {
		return err
	}
	dir, err := os.Open("/etc")
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func managedHostStatus(intent ManagedHostIntent) (ManagedHostResult, error) {
	lock, err := openManagedJournal()
	if err != nil {
		return ManagedHostResult{}, err
	}
	defer lock.Close()
	if err := requireManagedAuthorization(intent); err != nil {
		return ManagedHostResult{}, err
	}
	for _, name := range []string{"operation.json", intent.Operation + ".json"} {
		record, err := loadManagedRecord(name)
		if err != nil {
			return ManagedHostResult{}, err
		}
		if record.Intent == intent {
			return record.result(), nil
		}
	}
	return ManagedHostResult{Intent: intent, Phase: "not-started"}, nil
}

func requireManagedAuthorization(intent ManagedHostIntent) error {
	authorized, err := loadManagedAuthorization(managedAuthorizationFile)
	if err != nil {
		return err
	}
	if intent != authorized {
		return fmt.Errorf("the requested operation differs from the host authorization")
	}
	return nil
}

// ServeManagedHostRequest is suitable for a fixed, authenticated host
// transport. It accepts one authorized request and emits one redacted result.
func ServeManagedHostRequest(ctx context.Context, input io.Reader, output io.Writer) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("managed network requests require an enrolled host worker")
	}
	request, err := decodeManagedHostRequest(input)
	if err != nil {
		return err
	}
	var result ManagedHostResult
	switch request.Action {
	case "apply":
		result, err = applyManagedHost(ctx, request.Intent, true)
	case "status":
		result, err = managedHostStatus(request.Intent)
	case "cancel":
		result, err = cancelManagedHost(ctx, request.Intent)
	case "confirm":
		result, err = confirmManagedHost(ctx, request.Intent)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(result)
}
