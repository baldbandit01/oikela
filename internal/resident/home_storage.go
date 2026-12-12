package resident

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/backup"
	"oikela/internal/proxmox"
)

const backupCredentialsFile = "home-backup-credentials.json"

type homeBackupOperation struct {
	ID, Proof, Destination, Fingerprint, Username, Hostname, Phase, SnapshotID string
	VerifiedAt                                                                 time.Time
	Mount                                                                      *backup.MountedDestination `json:",omitempty"`
	MountPrepared                                                              bool                       `json:",omitempty"`
}

func (op homeBackupOperation) matches(binding backup.Binding) bool {
	if binding.Destination() != op.Destination || binding.Fingerprint != op.Fingerprint ||
		binding.Username != op.Username || binding.Hostname != op.Hostname {
		return false
	}
	if op.Mount == nil {
		return binding.Mount == nil
	}
	return binding.Mount != nil && *op.Mount == *binding.Mount && binding.RepositoryID == op.ID
}

func (p *providerControl) primaryStorage(ctx context.Context) (proxmox.NodeStorage, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.primaryStorageLocked(ctx)
}

func (p *providerControl) primaryStorageLocked(ctx context.Context) (proxmox.NodeStorage, error) {
	if p.credentials == nil {
		return proxmox.NodeStorage{}, fmt.Errorf("connect your hardware first")
	}
	audit, _, err := p.credentials.clients(ctx)
	if err != nil {
		return proxmox.NodeStorage{}, fmt.Errorf("Oikela could not check storage using its scoped credentials")
	}
	stores, err := audit.NodeStorage(ctx, p.credentials.Target.Node)
	if err != nil {
		return proxmox.NodeStorage{}, fmt.Errorf("Oikela could not read available storage")
	}
	for _, store := range proxmox.RecommendStorage(stores).Disks {
		if store.ID == p.credentials.Target.DiskStorage {
			return store, nil
		}
	}
	return proxmox.NodeStorage{}, fmt.Errorf("the selected system storage is unavailable or has insufficient free capacity")
}

func (p *providerControl) verifyHomeBackup(ctx context.Context, form url.Values) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fatal != nil || (p.ctx != nil && p.ctx.Err() != nil) {
		return fmt.Errorf("Oikela needs to recover its setup state before verifying backup")
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		return fmt.Errorf("wait for the controller update before verifying backup")
	}
	if p.state.Home == nil || p.state.HomeDNS == nil || p.state.HomeDNS.Phase != "verified" ||
		p.state.HomeDNS.Domain != p.state.Home.Domain || p.credentials == nil ||
		!p.state.SiteReadiness.matches(p.credentials.Target) || p.state.Job == nil || p.state.Job.Status != "ready" ||
		!p.state.SiteReadiness.confirmsJob(p.state.Job.Review.Plan) {
		return fmt.Errorf("verify your environment and domain before choosing protection")
	}
	ctx, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	storage, err := p.primaryStorageLocked(ctx)
	if err != nil {
		return err
	}
	operation := p.state.HomeBackup
	var binding backup.Binding
	if form.Get("action") == "retry-backup" {
		if operation == nil || operation.Phase != "verifying" || p.state.Home.PrimaryStorage != storage.ID {
			return fmt.Errorf("there is no matching backup verification to resume")
		}
		if err := readPrivateJSON(p.dir, backupCredentialsFile, &binding); err != nil || !operation.matches(binding) {
			return fmt.Errorf("the recorded backup credential could not be recovered")
		}
	} else {
		if form.Get("primary_storage") != storage.ID {
			return fmt.Errorf("choose the currently available primary storage")
		}
		if operation != nil && operation.Phase != "connecting" {
			return fmt.Errorf("resume the recorded backup verification before changing the destination")
		}
		id, err := secret()
		if err != nil {
			return err
		}
		if form.Get("action") == "verify-mounted-backup" {
			if form.Get("mount_password") != form.Get("mount_password_confirm") || form.Get("mount_password_saved") != "yes" {
				return fmt.Errorf("confirm the password and keep a copy independent of this hardware")
			}
			destinations, err := backup.DiscoverMountedDestinations()
			if err != nil {
				return err
			}
			for _, destination := range destinations {
				if destination.Path == form.Get("backup_mount") {
					binding, err = backup.NewMountedBinding(destination, id[:24], form.Get("mount_password"))
					if err != nil {
						return err
					}
					break
				}
			}
			if binding.Mount == nil {
				return fmt.Errorf("the selected backup filesystem is no longer available")
			}
		} else {
			fingerprint := strings.TrimSpace(form.Get("backup_fingerprint"))
			if fingerprint == "" {
				fingerprint, err = backup.DiscoverFingerprint(ctx, strings.TrimSpace(form.Get("backup_url")))
				if err != nil {
					return err
				}
			}
			binding, err = backup.NewBinding(form.Get("backup_url"), fingerprint,
				form.Get("backup_username"), form.Get("backup_hostname"), form.Get("backup_password"))
			if err != nil {
				return err
			}
		}
		proof, err := secret()
		if err != nil {
			return err
		}
		data, err := json.Marshal(binding)
		if err != nil {
			return fmt.Errorf("could not prepare the backup credential")
		}
		if err := atomicWrite(filepath.Join(p.dir, backupCredentialsFile), data); err != nil {
			return fmt.Errorf("could not store the backup credential securely")
		}
		operation = &homeBackupOperation{ID: id[:24], Proof: proof, Destination: binding.Destination(),
			Fingerprint: binding.Fingerprint, Username: binding.Username, Hostname: binding.Hostname, Phase: "connecting", Mount: binding.Mount}
		home := *p.state.Home
		home.PrimaryStorage = storage.ID
		p.state.Home, p.state.HomeBackup = &home, operation
		if err := p.save(); err != nil {
			return fmt.Errorf("could not record the backup verification")
		}
	}
	binary, err := backup.EnsureBinary(ctx, filepath.Join(p.dir, "tools"))
	if err != nil {
		return err
	}
	if binding.Mount != nil && !operation.MountPrepared {
		operation.Phase = "verifying"
		if err := p.save(); err != nil {
			return err
		}
		if err := backup.PrepareMountedRepository(binding); err != nil {
			return err
		}
		operation.MountPrepared = true
		if err := p.save(); err != nil {
			return err
		}
	}
	client, err := backup.NewClient(binary, filepath.Join(p.dir, "backup-"+operation.ID), binding)
	if err != nil {
		return err
	}
	defer client.Close()
	if binding.Mount != nil {
		err = client.InitializeMounted(ctx)
	} else {
		err = client.Connect(ctx)
	}
	if err != nil {
		return err
	}
	operation.Phase = "verifying"
	if err := p.save(); err != nil {
		return fmt.Errorf("could not record backup verification before writing")
	}
	snapshot, err := client.VerifyDestination(ctx, operation.ID, operation.Proof)
	if err != nil {
		return err
	}
	operation.Phase, operation.SnapshotID, operation.VerifiedAt = "verified", snapshot, time.Now().UTC()
	if err := p.save(); err != nil {
		operation.Phase, operation.SnapshotID, operation.VerifiedAt = "verifying", "", time.Time{}
		return fmt.Errorf("could not record the verified backup destination")
	}
	return nil
}

func (p *providerControl) serveHomeStorage(w http.ResponseWriter, r *http.Request, host, csrf string) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	view := p.view("", nil)
	if !view.environmentVerified() || view.State.Home == nil || view.State.HomeDNS == nil ||
		view.State.HomeDNS.Domain != view.State.Home.Domain || view.State.HomeDNS.Phase != "verified" {
		http.Redirect(w, r, "/setup/home", http.StatusSeeOther)
		return
	}
	var message string
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if r.Header.Get("Origin") != controllerOrigin(host) || r.ParseForm() != nil || !equal(r.PostForm.Get("csrf"), csrf) {
			http.Error(w, "Invalid request", http.StatusForbidden)
			return
		}
		if action := r.PostForm.Get("action"); action != "verify-backup" && action != "verify-mounted-backup" && action != "retry-backup" {
			http.Error(w, "Invalid storage setup action", http.StatusBadRequest)
			return
		}
		if err := p.verifyHomeBackup(r.Context(), r.PostForm); err == nil {
			http.Redirect(w, r, "/setup/storage", http.StatusSeeOther)
			return
		} else {
			message = err.Error()
		}
		view = p.view("", nil)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	storage, err := p.primaryStorage(ctx)
	if err != nil && message == "" {
		message = err.Error()
	}
	model := struct {
		Header      homeHeader
		Home        *homeIntent
		Storage     proxmox.NodeStorage
		Backup      *homeBackupOperation
		Mounts      []backup.MountedDestination
		CSRF, Error string
	}{Header: homeHeader{Name: view.State.Home.Name}, Home: view.State.Home, Storage: storage, Backup: view.State.HomeBackup, CSRF: csrf, Error: message}
	model.Mounts, _ = backup.DiscoverMountedDestinations()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if message != "" && r.Method == http.MethodPost {
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = setupCheckpoint.ExecuteTemplate(w, "home-storage", model)
}
