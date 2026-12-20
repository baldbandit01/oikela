package resident

import (
	"archive/tar"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/backup"
	"oikela/internal/household"
)

//go:embed home_capture.sh
var homeCaptureScript string

var errInvalidHouseholdArchive = errors.New("the restored archive did not contain the complete household capture")

func (p *providerControl) startHouseholdBackup(access *identityAccess) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	op := p.state.HomePreparation
	if p.fatal != nil || p.running || p.ctx == nil || p.ctx.Err() != nil || op == nil || p.credentials == nil || p.state.Job == nil || p.state.HomeBackup == nil || p.state.HomeBackup.Phase != "verified" {
		return fmt.Errorf("wait for the current household preparation step")
	}
	first := op.Phase == "recovery" && op.Status == "waiting"
	retry := (op.Phase == "backup" || op.Phase == "retiring") && op.Status == "interrupted"
	if !first && !retry {
		return fmt.Errorf("there is no household backup to resume")
	}
	var pending pendingHomeRecovery
	if err := readPrivateJSON(p.dir, pendingHomeRecoveryFile, &pending); err != nil || pending.WorkloadDigest != op.Plan.WorkloadDigest || pending.ConfirmedAt.IsZero() {
		return fmt.Errorf("verify your independent recovery password first")
	}
	if _, _, ok := recoveryHashParts(pending.Verifier); !ok {
		return fmt.Errorf("independent recovery needs attention")
	}
	link, err := access.record()
	if err != nil || !access.isManagedOwner(link) {
		return fmt.Errorf("the permanent owner account must be verified first")
	}
	if op.CaptureID == "" {
		id, err := secret()
		if err != nil {
			return err
		}
		op.CaptureID = id[:24]
	}
	if op.Plan.CoreOnly && op.AccessVerifiedAt.IsZero() {
		return fmt.Errorf("confirm owner access before protecting your home")
	}
	op.RecoveryVerifiedAt = pending.ConfirmedAt
	if first {
		op.Phase = "backup"
	}
	op.Status, op.Detail, op.Updated = "running", "Capturing and restoring the first household backup.", time.Now().UTC()
	if err := p.save(); err != nil {
		return err
	}
	p.running = true
	job := *p.state.Job
	destination := *p.state.HomeBackup
	capture := op.CaptureID
	if op.Phase == "retiring" {
		capture = ""
	}
	p.jobs.Add(1)
	go func() {
		defer p.jobs.Done()
		ctx, cancel := context.WithTimeout(p.ctx, 45*time.Minute)
		defer cancel()
		var receipt backup.Receipt
		var err error
		if capture != "" {
			receipt, err = p.captureHousehold(ctx, job, destination, capture, "", pending.Verifier, op.Plan.archiveProfile())
			if errors.Is(err, errInvalidHouseholdArchive) {
				// The recorded object was retrieved but independently rejected.
				// Preserve it and capture into a new operation-owned source.
				id, idErr := secret()
				if idErr == nil {
					p.mu.Lock()
					op.CaptureID = id[:24]
					op.Detail = "The previous backup was incomplete. Oikela is capturing a new copy."
					op.Updated = time.Now().UTC()
					idErr = p.save()
					p.mu.Unlock()
				}
				if idErr != nil {
					err = idErr
				} else {
					receipt, err = p.captureHousehold(ctx, job, destination, id[:24], "", pending.Verifier, op.Plan.archiveProfile())
				}
			}
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.running = false
		if err == nil && capture != "" {
			op.Receipt, op.BackupVerifiedAt = receipt, time.Now().UTC()
			op.Phase, op.Detail = "retiring", "The household backup restored successfully. Confirming permanent recovery access."
			err = p.save()
		}
		if err == nil {
			_, workload, providerErr := p.credentials.clients(ctx)
			if providerErr == nil {
				providerErr = workload.EnableHomeStartup(ctx, job.Review.Plan, job.Review.Digest)
			}
			if providerErr != nil {
				err = fmt.Errorf("Oikela could not confirm the household will start after a host restart: %w", providerErr)
			}
		}
		if err == nil {
			err = p.retireSetupRecovery(access, pending, op)
		}
		if err == nil {
			op.SetupRetiredAt = time.Now().UTC()
			op.Status, op.Phase, op.Detail = "complete", "complete", "Owner access, independent recovery and the first restored household backup are verified."
		} else {
			op.Status, op.Detail = "interrupted", err.Error()
			if errors.Is(err, errInvalidHouseholdArchive) {
				op.CaptureID = ""
			}
		}
		op.Updated = time.Now().UTC()
		if p.save() == nil && err == nil {
			_ = os.Remove(filepath.Join(p.dir, pendingHomeRecoveryFile))
		}
	}()
	return nil
}

func (p *providerControl) retireSetupRecovery(access *identityAccess, pending pendingHomeRecovery, op *homePreparation) error {
	if op.Receipt.SnapshotID == "" || op.Receipt.SHA256 == "" || op.BackupVerifiedAt.IsZero() {
		return fmt.Errorf("the household backup must be confirmed before retiring the setup password")
	}
	lock, err := claimLock(p.dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if _, err := access.controller.recoveryVerifier(); err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(p.dir, "recovery.sha256"), []byte(pending.Verifier)); err != nil {
		return fmt.Errorf("the independent recovery password could not be activated")
	}
	access.mu.Lock()
	defer access.mu.Unlock()
	for key, session := range access.sessions {
		if session.method == "local recovery" {
			delete(access.sessions, key)
		}
	}
	return nil
}

func (p *providerControl) captureHousehold(ctx context.Context, job providerJob, destination homeBackupOperation, id, series, verifier string, profile householdArchiveProfile) (backup.Receipt, error) {
	if err := p.retireHouseholdProvisioning(ctx, job, profile); err != nil {
		return backup.Receipt{}, err
	}
	var identity householdIdentity
	if err := readPrivateJSON(p.dir, householdIdentityFile, &identity); err != nil {
		return backup.Receipt{}, err
	}
	var binding backup.Binding
	if err := readPrivateJSON(p.dir, backupCredentialsFile, &binding); err != nil || !destination.matches(binding) {
		return backup.Receipt{}, fmt.Errorf("the reviewed backup destination could not be recovered")
	}
	binary, err := backup.EnsureBinary(ctx, filepath.Join(p.dir, "tools"))
	if err != nil {
		return backup.Receipt{}, err
	}
	client, err := backup.NewClient(binary, filepath.Join(p.dir, "backup-"+destination.ID), binding)
	if err != nil {
		return backup.Receipt{}, err
	}
	defer client.Close()
	checkMember, err := memberEvidence(p.dir)
	if err != nil {
		return backup.Receipt{}, err
	}
	return client.Capture(ctx, id, series, func(w io.Writer) error {
		// Only a new producer may replace the pending interval. A reconciliation
		// that finds an existing snapshot skips this callback entirely.
		if err := p.recordWindow(id, captureWindow{}); err != nil {
			return err
		}
		start := time.Now().UTC()
		if err := p.streamHouseholdCapture(ctx, w, job, id, verifier, profile); err != nil {
			return err
		}
		return p.recordWindow(id, captureWindow{start, time.Now().UTC()})
	}, func(r io.Reader) error {
		return verifyCaptureRecords(r, id, verifier, identity.Clients.PortalID != "", profile, checkMember)
	})
}

func (p *providerControl) retireHouseholdProvisioning(ctx context.Context, job providerJob, profile householdArchiveProfile) error {
	var identity householdIdentity
	if err := readPrivateJSON(p.dir, householdIdentityFile, &identity); err != nil || identity.Domain == "" {
		return fmt.Errorf("the household sign-in state is unavailable")
	}
	if identity.Bootstrap.Activation == "" {
		return nil
	}
	var cert household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &cert); err != nil || cert.Domain != identity.Domain {
		return fmt.Errorf("the household certificate is unavailable")
	}
	if !identity.ProvisioningRetired {
		token, err := p.householdProvisionToken(ctx, job.Review.Plan, job.HostKey)
		if err != nil {
			return err
		}
		client, err := household.IdentityClient(cert, identity.Address)
		if err != nil {
			return err
		}
		registry := household.Registry{Client: client, Issuer: "https://auth." + identity.Domain, Token: token}
		if err := registry.RetireSetup(ctx, identity.Bootstrap.Username, identity.Clients, profile != legacyPhotosArchive); err != nil {
			return err
		}
		identity.ProvisioningRetired = true
		data, err := json.Marshal(identity)
		if err != nil {
			return err
		}
		if err := atomicWrite(filepath.Join(p.dir, householdIdentityFile), data); err != nil {
			return err
		}
	}
	if err := p.scrubGuestBootstrap(ctx, job, identity); err != nil {
		return err
	}
	identity.Bootstrap.Activation = ""
	data, err := json.Marshal(identity)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(p.dir, householdIdentityFile), data)
}

func (p *providerControl) scrubGuestBootstrap(ctx context.Context, job providerJob, identity householdIdentity) error {
	plan := job.Review.Plan
	review, err := plan.Review()
	address, addressErr := netip.ParsePrefix(plan.Address)
	domain, valid := normalizeHomeDomain(identity.Domain)
	if err != nil || review.Digest != job.Review.Digest || addressErr != nil || address.Addr().String() != identity.Address || !valid || domain != identity.Domain {
		return fmt.Errorf("the household identity cleanup scope could not be confirmed")
	}
	var certificate household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &certificate); err != nil || certificate.Domain != domain {
		return fmt.Errorf("the household certificate trust settings are unavailable")
	}
	args, cleanup, err := p.guestSSH(job.Review.Plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	const script = `set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = "$OIKELA_WORKLOAD"
cd identity
curl_trust=(--cacert ca.pem)
if [ "$OIKELA_SYSTEM_TRUST" = true ]; then
  test "$(cat ca.pem)" = system
  curl_trust=()
fi
if [ ! -e owner-activation-retired ]; then
  replacement="$(openssl rand -hex 32)Aa9!"
  sed "s/^OWNER_ACTIVATION=.*/OWNER_ACTIVATION=$replacement/" .env >.env.new
  mv .env.new .env
  docker compose up -d --no-deps --force-recreate api >&2
  for i in $(seq 1 45); do
    if curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "auth.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://auth.$OIKELA_DOMAIN/.well-known/openid-configuration" >/dev/null; then break; fi
    sleep 2
  done
  curl -fsS --max-time 5 "${curl_trust[@]}" --resolve "auth.$OIKELA_DOMAIN:443:$OIKELA_ADDRESS" "https://auth.$OIKELA_DOMAIN/.well-known/openid-configuration" >/dev/null
  rm -f /var/lib/docker/volumes/oikela-identity_bootstrap/_data/provision.pat
  printf '%s\n' "$OIKELA_WORKLOAD" >owner-activation-retired
fi
test "$(cat owner-activation-retired)" = "$OIKELA_WORKLOAD"
`
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader(fmt.Sprintf("OIKELA_WORKLOAD='%s'\nOIKELA_DOMAIN='%s'\nOIKELA_ADDRESS='%s'\nOIKELA_SYSTEM_TRUST=%t\n", job.Review.Plan.OperationID, identity.Domain, identity.Address, certificate.SystemTrust) + script)
	if err := command.Run(); err != nil {
		return fmt.Errorf("the temporary sign-in setup material could not be retired safely: %w", err)
	}
	return nil
}

func (p *providerControl) streamHouseholdCapture(ctx context.Context, destination io.Writer, job providerJob, id, verifier string, profile householdArchiveProfile) error {
	if profile != legacyPhotosArchive && profile != coreOnlyArchive && profile != coreWithPhotosArchive {
		return errInvalidHouseholdArchive
	}
	plan := job.Review.Plan
	review, err := plan.Review()
	if err != nil || review.Digest != job.Review.Digest {
		return fmt.Errorf("the household workload capture identity was not confirmed")
	}
	args, cleanup, err := p.guestSSH(plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	cmd := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	cmd.Stdin = strings.NewReader(fmt.Sprintf("OIKELA_WORKLOAD='%s'\nOIKELA_CAPTURE='%s'\nOIKELA_ARCHIVE_PROFILE='%s'\n", plan.OperationID, id, profile) + homeCaptureScript)
	remote, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start household capture over its trusted connection")
	}
	archive := tar.NewWriter(destination)
	err = appendGuestCapture(archive, remote, id)
	if err != nil {
		_ = cmd.Process.Kill()
	}
	_, readErr := io.Copy(io.Discard, remote)
	waitErr := cmd.Wait()
	if exit, ok := waitErr.(*exec.ExitError); ok && profile != coreOnlyArchive {
		switch exit.ExitCode() {
		case 76:
			return fmt.Errorf("Photos was stopped by its owner. Start Photos before retrying this backup")
		case 75:
			return fmt.Errorf("backup interrupted. Photos recovery was not confirmed. Check access and the managed service before retrying")
		}
	}
	if err != nil {
		return err
	}
	if readErr != nil || waitErr != nil {
		return fmt.Errorf("the household capture was interrupted. Check service access separately before retrying")
	}
	records := []string{providerStateFile, providerSecretsFile, oidcSettingsFile, householdCertificateFile, householdIdentityFile, dnsCredentialsFile}
	if demoPhotos {
		if _, err := os.Lstat(filepath.Join(p.dir, memberFile)); !os.IsNotExist(err) {
			records = append(records, memberFile)
		}
	}
	var certificate household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &certificate); err != nil {
		return err
	}
	if certificate.SystemTrust {
		records = append(records, homeACMEFile)
		if _, err := os.Lstat(filepath.Join(p.dir, pendingACMEChallengeFile)); !os.IsNotExist(err) {
			records = append(records, pendingACMEChallengeFile)
		}
	}
	for _, name := range records {
		filename := filepath.Join(p.dir, name)
		info, err := os.Lstat(filename)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 1<<20 {
			return fmt.Errorf("controller recovery record %s could not be confirmed", name)
		}
		bytes, err := os.ReadFile(filename)
		if err != nil {
			return err
		}
		if err := writeCaptureEntry(archive, "controller/"+name, bytes); err != nil {
			return err
		}
	}
	if err := writeCaptureEntry(archive, "controller/recovery.sha256", []byte(verifier)); err != nil {
		return err
	}
	if err := writeCaptureEntry(archive, "capture-complete", []byte(id+"\n")); err != nil {
		return err
	}
	return archive.Close()
}

func appendGuestCapture(archive *tar.Writer, source io.Reader, id string) error {
	reader := tar.NewReader(source)
	sawMarker := false
	for {
		entry, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("could not read the household workload capture")
		}
		name := strings.TrimSuffix(entry.Name, "/")
		if name == "" || path.Clean(name) != name || strings.HasPrefix(name, "/") || name == ".." || strings.HasPrefix(name, "../") ||
			(entry.Typeflag != tar.TypeReg && entry.Typeflag != tar.TypeDir) {
			return fmt.Errorf("unexpected file in the household workload capture")
		}
		if name == "guest-capture" {
			marker, err := io.ReadAll(io.LimitReader(reader, 64))
			if err != nil || string(marker) != id+"\n" {
				return fmt.Errorf("the workload capture marker did not match the reviewed operation")
			}
			sawMarker = true
			if err := writeCaptureEntry(archive, "guest/guest-capture", marker); err != nil {
				return err
			}
			continue
		}
		header := *entry
		header.Name = "guest/" + name
		header.PAXRecords = nil
		header.Xattrs = nil
		if err := archive.WriteHeader(&header); err != nil {
			return err
		}
		if _, err := io.Copy(archive, reader); err != nil {
			return err
		}
	}
	if !sawMarker {
		return fmt.Errorf("the workload did not confirm a complete capture")
	}
	return nil
}

func writeCaptureEntry(archive *tar.Writer, name string, data []byte) error {
	if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err := archive.Write(data)
	return err
}

type householdArchiveProfile string

const (
	legacyPhotosArchive   householdArchiveProfile = "legacy-photos"
	coreOnlyArchive       householdArchiveProfile = "core-v1"
	coreWithPhotosArchive householdArchiveProfile = "core-with-photos-v1"
)

// Legacy archives remain readable with the original required Photos entries.
// Core-only is explicit and must never be inferred from missing app data.
func verifyHouseholdArchive(source io.Reader, id, verifier string, portal bool) error {
	return verifyHouseholdArchiveProfile(source, id, verifier, portal, legacyPhotosArchive)
}

// Recovery creates parent directories as needed and never replaces files.
// Validate the same tree during readback, before advancing the good receipt.
type recoveryTree map[string]byte

func (tree recoveryTree) add(entry *tar.Header) (string, error) {
	const implicitDir = 1
	name := strings.TrimSuffix(entry.Name, "/")
	if !filepath.IsLocal(name) || path.Clean(name) != name || name == "." ||
		(name != "capture-complete" && !strings.HasPrefix(name, "guest/") && !strings.HasPrefix(name, "controller/")) ||
		(entry.Typeflag != tar.TypeReg && entry.Typeflag != tar.TypeDir) {
		return "", errInvalidHouseholdArchive
	}
	if previous, exists := tree[name]; exists && !(previous == implicitDir && entry.Typeflag == tar.TypeDir) {
		return "", errInvalidHouseholdArchive
	}
	for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
		if previous, exists := tree[parent]; exists {
			if previous == tar.TypeReg {
				return "", errInvalidHouseholdArchive
			}
			break
		}
		tree[parent] = implicitDir
	}
	tree[name] = entry.Typeflag
	return name, nil
}

const memberFile = "photos-member.json"

func verifyHouseholdArchiveProfile(source io.Reader, id, verifier string, portal bool, profile householdArchiveProfile) error {
	return verifyCaptureRecords(source, id, verifier, portal, profile, nil)
}

func verifyCaptureRecords(source io.Reader, id, verifier string, portal bool, profile householdArchiveProfile, checkMember func([]byte) error) error {
	var archivedMember []byte
	reader := tar.NewReader(source)
	tree := recoveryTree{}
	required := map[string]bool{"guest/identity.dump": false, "guest/identity/compose.yaml": false, "guest/identity/.env": false, "guest/login-client.pat": false, "guest/guest-capture": false, "controller/" + providerStateFile: false, "controller/" + providerSecretsFile: false, "controller/" + oidcSettingsFile: false, "controller/" + householdCertificateFile: false, "controller/" + householdIdentityFile: false, "controller/" + dnsCredentialsFile: false, "controller/recovery.sha256": false, "capture-complete": false}
	switch profile {
	case legacyPhotosArchive, coreWithPhotosArchive:
		for _, file := range []string{"guest/photos.dump", "guest/library", "guest/compose.yaml", "guest/compose.access.yaml", "guest/photos-config.json"} {
			required[file] = false
		}
	case coreOnlyArchive:
	default:
		return errInvalidHouseholdArchive
	}
	if profile != legacyPhotosArchive {
		if !portal {
			return errInvalidHouseholdArchive
		}
		for _, file := range []string{"guest/archive-profile", "guest/identity/routes.yaml", "guest/identity/ca.pem", "guest/identity/tls.pem", "guest/identity/tls.key", "guest/oikela-home-portal/operation"} {
			required[file] = false
		}
	}
	if profile == coreWithPhotosArchive {
		for _, file := range []string{"guest/.env", "guest/.photos-admin.json", "guest/oauth-ca.pem"} {
			required[file] = false
		}
	}
	if portal {
		for _, file := range []string{"guest/oikela-home-portal/config.json", "guest/oikela-home-portal/oikela", "guest/oikela-home-portal.service"} {
			required[file] = false
		}
	}
	systemTrust, acmeCredentials := false, false
	for {
		entry, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return errInvalidHouseholdArchive
		}
		if _, err := tree.add(entry); err != nil {
			return err
		}
		if profile == legacyPhotosArchive && entry.Name == "guest/archive-profile" {
			return errInvalidHouseholdArchive
		}
		if profile == coreOnlyArchive {
			name := strings.TrimSuffix(entry.Name, "/")
			if name == "guest/photos.dump" || name == "guest/compose.yaml" || name == "guest/compose.access.yaml" ||
				name == "guest/photos-config.json" || name == "guest/library" || strings.HasPrefix(name, "guest/library/") {
				return errInvalidHouseholdArchive
			}
		}
		if checkMember != nil && entry.Name == "controller/"+memberFile {
			if entry.Typeflag != tar.TypeReg || entry.Size < 1 || entry.Size > 1<<20 {
				return errInvalidHouseholdArchive
			}
			archivedMember, err = io.ReadAll(reader)
			if err != nil {
				return errInvalidHouseholdArchive
			}
			continue
		}
		if entry.Name == "controller/"+homeACMEFile {
			if acmeCredentials || entry.Typeflag != tar.TypeReg || entry.Size < 1 || entry.Size > 1<<20 {
				return errInvalidHouseholdArchive
			}
			var credentials homeACMEProfile
			if err := json.NewDecoder(reader).Decode(&credentials); err != nil || credentials.Domain == "" ||
				credentials.DNS.Zone != credentials.Domain+"." || !validACMEURL(credentials.Directory) ||
				!validACMEURL(credentials.AccountID) || len(credentials.AccountKey) == 0 {
				return errInvalidHouseholdArchive
			}
			acmeCredentials = true
			continue
		}
		seen, needed := required[entry.Name]
		if !needed {
			continue
		}
		if seen {
			return errInvalidHouseholdArchive
		}
		switch entry.Name {
		case "guest/identity/ca.pem":
			if entry.Typeflag != tar.TypeReg || entry.Size < 1 || entry.Size > 1<<20 {
				return errInvalidHouseholdArchive
			}
			data, err := io.ReadAll(reader)
			if err != nil {
				return errInvalidHouseholdArchive
			}
			systemTrust = string(data) == "system\n"
		case "guest/photos.dump", "guest/identity.dump":
			var header [5]byte
			if entry.Size < 1024 {
				return errInvalidHouseholdArchive
			}
			if _, err := io.ReadFull(reader, header[:]); err != nil || string(header[:]) != "PGDMP" {
				return errInvalidHouseholdArchive
			}
		case "guest/library":
			if entry.Typeflag != tar.TypeDir {
				return errInvalidHouseholdArchive
			}
		case "guest/archive-profile":
			value, err := io.ReadAll(io.LimitReader(reader, 64))
			if err != nil || entry.Typeflag != tar.TypeReg || string(value) != string(profile)+"\n" {
				return errInvalidHouseholdArchive
			}
		case "guest/guest-capture", "capture-complete", "controller/recovery.sha256":
			expected := id + "\n"
			if entry.Name == "controller/recovery.sha256" {
				expected = verifier
			}
			value, err := io.ReadAll(io.LimitReader(reader, 1024))
			if err != nil || string(value) != expected {
				return errInvalidHouseholdArchive
			}
		default:
			if entry.Typeflag != tar.TypeReg || entry.Size == 0 {
				return errInvalidHouseholdArchive
			}
		}
		required[entry.Name] = true
	}
	for _, present := range required {
		if !present {
			return errInvalidHouseholdArchive
		}
	}
	if systemTrust != acmeCredentials {
		return errInvalidHouseholdArchive
	}
	if checkMember != nil {
		return checkMember(archivedMember)
	}
	return nil
}
