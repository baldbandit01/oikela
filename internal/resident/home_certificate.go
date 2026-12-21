package resident

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/household"
)

const nextHomeCertificateFile = "household-certificate-next.json"

//go:embed home_certificate.sh
var homeCertificateScript string

func (p *providerControl) refreshHouseholdCertificate() {
	p.mu.Lock()
	op := p.state.HomePreparation
	if p.running || p.fatal != nil || p.ctx.Err() != nil || p.credentials == nil || p.state.Job == nil || op == nil || op.Status == "running" {
		p.mu.Unlock()
		return
	}
	switch op.Phase {
	case "owner-activation", "access-verification", "recovery", "complete":
	default:
		p.mu.Unlock()
		return
	}
	var certificate household.Certificate
	if err := readPrivateJSON(p.dir, householdCertificateFile, &certificate); err != nil || certificate.Domain != op.Plan.Home.Domain || !certificate.NeedsRenewal(time.Now()) {
		p.mu.Unlock()
		return
	}
	var update updateState
	if err := readPrivateJSON(p.dir, updateStateFile, &update); err != nil || update.busy() {
		p.mu.Unlock()
		return
	}
	p.running = true
	job := *p.state.Job
	p.mu.Unlock()
	timeout := 2 * time.Minute
	if certificate.SystemTrust {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(p.ctx, timeout)
	defer cancel()
	err := p.applyHouseholdCertificate(ctx, job, certificate)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.running = false
	nextIssue := ""
	if err != nil {
		nextIssue = "Oikela could not renew the household certificate. Check the certificate authority and private home connection."
	}
	if p.state.HomeCertificateIssue != nextIssue {
		p.state.HomeCertificateIssue = nextIssue
		_ = p.save()
	}
}

func (p *providerControl) applyHouseholdCertificate(ctx context.Context, job providerJob, current household.Certificate) error {
	return p.rotateHouseholdCertificate(ctx, job, current, current.PhotosName)
}

func (p *providerControl) rotateHouseholdCertificate(ctx context.Context, job providerJob, current household.Certificate, photosName bool) error {
	plan := job.Review.Plan
	review, err := plan.Review()
	address, addressErr := netip.ParsePrefix(plan.Address)
	domain, valid := normalizeHomeDomain(current.Domain)
	if err != nil || review.Digest != job.Review.Digest || addressErr != nil || !valid || domain != current.Domain {
		return fmt.Errorf("the household certificate renewal scope could not be confirmed")
	}
	var next household.Certificate
	if err := readPrivateJSON(p.dir, nextHomeCertificateFile, &next); err != nil {
		return err
	}
	if next.Domain == "" || next.Leaf == current.Leaf {
		if current.SystemTrust {
			var profile homeACMEProfile
			if err := readPrivateJSON(p.dir, homeACMEFile, &profile); err != nil {
				return err
			}
			next, err = p.issueHomeACME(ctx, domain, profile, photosName)
		} else {
			next, err = current.Renew(time.Now())
		}
		if err != nil {
			return err
		}
		data, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if err := atomicWrite(filepath.Join(p.dir, nextHomeCertificateFile), data); err != nil {
			return err
		}
	}
	if next.Domain != domain || next.SystemTrust != current.SystemTrust || next.CA != current.CA || next.CAKey != current.CAKey ||
		(current.SystemTrust && next.PhotosName != photosName) {
		return fmt.Errorf("the renewed certificate could not be reconciled with the recorded authority")
	}
	if _, err := next.Trust(domain); err != nil {
		return err
	}
	hash := func(value string) string { sum := sha256.Sum256([]byte(value)); return hex.EncodeToString(sum[:]) }
	encode := func(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }
	var script strings.Builder
	for _, item := range [][2]string{
		{"OIKELA_WORKLOAD", plan.OperationID}, {"OIKELA_DOMAIN", domain}, {"OIKELA_ADDRESS", address.Addr().String()},
		{"OIKELA_SYSTEM_TRUST", fmt.Sprint(current.SystemTrust)},
		{"OIKELA_PHOTOS_NAME", fmt.Sprint(!current.SystemTrust || next.PhotosName)},
		{"OIKELA_EXPANDING_PHOTOS", fmt.Sprint(current.SystemTrust && !current.PhotosName && next.PhotosName)},
		{"OIKELA_OLD_CERT", hash(current.Leaf)}, {"OIKELA_OLD_KEY", hash(current.LeafKey)},
		{"OIKELA_NEW_CERT", hash(next.Leaf)}, {"OIKELA_NEW_KEY", hash(next.LeafKey)},
		{"OIKELA_LEAF", encode(next.Leaf)}, {"OIKELA_KEY", encode(next.LeafKey)},
		{"OIKELA_PREVIOUS_LEAF", encode(current.Leaf)}, {"OIKELA_PREVIOUS_KEY", encode(current.LeafKey)},
	} {
		fmt.Fprintf(&script, "%s='%s'\n", item[0], item[1])
	}
	script.WriteString(homeCertificateScript)
	args, cleanup, err := p.guestSSH(plan, job.HostKey)
	if err != nil {
		return err
	}
	defer cleanup()
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	command.Stdin = strings.NewReader(script.String())
	if err := command.Run(); err != nil {
		return fmt.Errorf("the household proxy did not confirm the renewed certificate: %w", err)
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(p.dir, householdCertificateFile), data); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(p.dir, nextHomeCertificateFile))
	return nil
}
