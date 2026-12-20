package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"oikela/internal/household"
)

//go:embed home_portal_install.sh
var homePortalInstall string

func (p *providerControl) installHomePortal(ctx context.Context, job providerJob, home homeIntent, identity householdIdentity, cert household.Certificate, coreOnly bool) error {
	if identity.Clients.PortalID == "" || identity.Clients.PortalSecret == "" || identity.Clients.Owner == "" {
		return fmt.Errorf("the private home sign-in client is unavailable")
	}
	review, err := job.Review.Plan.Review()
	if err != nil || review.Digest != job.Review.Digest || job.Review.Plan.OperationID == "" {
		return fmt.Errorf("could not confirm the household workload before installing home access")
	}
	cfg := household.PortalConfig{Domain: home.Domain, Address: identity.Address, Name: home.Name, Owner: home.Owner, Subject: identity.Clients.Owner, ClientID: identity.Clients.PortalID, ClientSecret: identity.Clients.PortalSecret, CA: cert.CA, SystemTrust: cert.SystemTrust, CoreOnly: coreOnly}
	if p.listenerHost != "" && p.listenerHost != "127.0.0.1:18794" {
		cfg.ControllerOrigin = controllerOrigin(p.listenerHost)
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	// The resident executable is the matching, checksum-bound portal binary.
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	file, err := os.Open(executable)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 96<<20 {
		return fmt.Errorf("unexpected Oikela portal executable")
	}
	var packet bytes.Buffer
	archive := tar.NewWriter(&packet)
	if err := archive.WriteHeader(&tar.Header{Name: "oikela", Mode: 0700, Size: info.Size()}); err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(archive, hash), file); err != nil {
		return err
	}
	if err := writeCaptureEntry(archive, "config.json", data); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	args, cleanup, err := p.guestSSH(job.Review.Plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	script := "OIKELA_WORKLOAD=" + job.Review.Plan.OperationID + "\nOIKELA_BINARY_SHA=" + hex.EncodeToString(hash.Sum(nil)) + "\n" + homePortalInstall
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -c '"+strings.ReplaceAll(script, "'", "'\\''")+"'")...)
	command.Stdin = &packet
	if err := command.Run(); err != nil {
		return fmt.Errorf("the household home service could not be installed on the verified workload: %w", err)
	}
	return nil
}

func (p *providerControl) verifyHomePortalOwner(ctx context.Context, job providerJob, subject string) error {
	args, cleanup, err := p.guestSSH(job.Review.Plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n head -c 128 /var/lib/oikela-home-portal/owner-verified")...)
	proof, err := command.Output()
	if err != nil || !equal(strings.TrimSpace(string(proof)), subject) {
		return fmt.Errorf("open your digital home and sign in with your household owner account before checking access")
	}
	return nil
}
