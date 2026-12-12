package resident

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"oikela/internal/proxmox"
)

const managedAccessFile = "managed-access.json"

type managedAccessChallenge struct {
	Operation, Code string
	Deadline        time.Time
	Approved        bool
}

func (p *providerControl) startManagedAccess(ctx context.Context, plan proxmox.WorkloadPlan, key string, result proxmox.ManagedHostResult) error {
	if time.Until(result.Deadline) < 20*time.Second {
		return fmt.Errorf("the dedicated network trial expired before the household check could start")
	}
	secretValue, err := secret()
	if err != nil {
		return err
	}
	code := strings.ToUpper(secretValue[:12])
	record := managedAccessChallenge{Operation: plan.OperationID, Code: code, Deadline: result.Deadline}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(p.dir, managedAccessFile), data); err != nil {
		return err
	}
	args, cleanup, err := p.guestSSH(plan, key)
	if err != nil {
		return err
	}
	defer cleanup()
	address := netip.MustParsePrefix(plan.Address).Addr()
	// The verification guest serves only a short-lived receipt. The proof
	// requires this receipt to arrive through the existing setup session.
	// The network request never receives owner or controller credentials.
	const script = `#!/bin/bash
set -eu
umask 077
dir=$(mktemp -d /run/oikela-managed-access.XXXXXXXX)
cat >"$dir/probe.py" <<'PY'
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import ipaddress
import sys
import time

address, gateway, controllers, deadline, code = sys.argv[1:]
class Probe(BaseHTTPRequestHandler):
    def do_GET(self):
        source = ipaddress.IPv4Address(self.client_address[0])
        if (self.path != '/' or source.is_loopback or source.is_unspecified
                or str(source) in (address, gateway, *controllers.split(",")) or time.time() >= float(deadline)):
            self.send_error(404)
            return
        page = ('<!doctype html><meta name="viewport" content="width=device-width">'
                '<title>Oikela network check</title><h1>Oikela network check</h1>'
                '<p>Enter this code in Oikela setup on your first device.</p><strong>'
                + code + '</strong>').encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(page)))
        self.end_headers()
        self.wfile.write(page)
    def log_message(self, *_):
        pass

class ProbeServer(HTTPServer):
    def get_request(self):
        client, source = super().get_request()
        client.settimeout(2)
        return client, source

server = ProbeServer((address, 17850), Probe)
server.timeout = 1
Path(sys.argv[0]).with_name("ready").touch()
while time.time() < float(deadline):
    server.handle_request()
PY
systemd-run --quiet --collect --unit=oikela-managed-access --property=RuntimeMaxSec=300 --property=ExecStopPost="/bin/rm -rf -- $dir" -- /usr/bin/python3 "$dir/probe.py" "$@"
for i in 1 2 3 4 5; do
  if test -f "$dir/ready"; then exit 0; fi
  sleep 1
done
exit 1
`
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -s")...)
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	var controllerAddresses []string
	for _, iface := range interfaces {
		if prefix, err := netip.ParsePrefix(iface.String()); err == nil && prefix.Addr().Is4() {
			controllerAddresses = append(controllerAddresses, prefix.Addr().String())
		}
	}
	qualifier := "set -- '" + address.String() + "' '" + plan.Gateway + "' '" +
		strings.Join(controllerAddresses, ",") + "' '" + fmt.Sprint(result.Deadline.Unix()) + "' '" + code + "'\n"
	command.Stdin = strings.NewReader(qualifier + script)
	if err := command.Run(); err != nil {
		return fmt.Errorf("the guest could not start the household device check: %w", err)
	}
	return nil
}

func (p *providerControl) keepManagedTrial(ctx context.Context, code string) error {
	job := p.state.Job
	if p.running || p.credentials == nil || job == nil || !job.ManagedTrial || job.Status != "awaiting-household" {
		return fmt.Errorf("the dedicated network is not waiting for its household access check")
	}
	connection, err := p.managedJobConnection(job.Review.Plan)
	if err != nil {
		return err
	}
	var challenge managedAccessChallenge
	if err := readPrivateJSON(p.dir, managedAccessFile, &challenge); err != nil ||
		!equal(challenge.Operation, job.Review.Plan.OperationID) ||
		!equal(challenge.Code, strings.ToUpper(strings.TrimSpace(code))) || !time.Now().Before(challenge.Deadline) {
		return fmt.Errorf("open the network check from a separate household device and enter its current code")
	}
	// Retain the intent to confirm before requesting the host change. A
	// lost reply can be reconciled without asking the device to repeat it.
	challenge.Approved = true
	data, err := json.Marshal(challenge)
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(p.dir, managedAccessFile), data); err != nil {
		return err
	}
	result, err := connection.Request(ctx, "confirm")
	if err != nil {
		return err
	}
	if err := p.finishManagedTrial(result); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(p.dir, managedAccessFile))
	return nil
}

func (p *providerControl) finishManagedTrial(result proxmox.ManagedHostResult) error {
	job := p.state.Job
	now := time.Now().UTC()
	ready := &siteReadiness{
		Target: p.credentials.Target, Checked: now, Address: job.Review.Plan.Address, Ready: true,
		Input: readinessInput{Mode: "managed", Subnet: result.Plan.Subnet.String(), Gateway: result.Plan.Gateway.String(),
			Address: result.Plan.Household.String(), Reserved: true},
		Checks: []readinessCheck{
			{Name: "Controller access", Status: "Checked", Detail: "Oikela verified the guest and its pinned SSH host key."},
			{Name: "Household device access", Status: "Checked", Detail: "A separate network client reached the verification guest."},
		},
	}
	next := *job
	next.Status, next.Detail, next.Updated = "ready", "The host kept the dedicated network after both access checks.", now
	next.SiteCheck = ready
	previous := p.state.SiteReadiness
	p.state.Job, p.state.SiteReadiness = &next, ready
	if err := p.save(); err != nil {
		p.state.Job, p.state.SiteReadiness = job, previous
		return err
	}
	return nil
}

func (job providerJob) ManagedDeviceURL() string {
	address, err := netip.ParsePrefix(job.Review.Plan.Address)
	if err != nil || !job.ManagedTrial {
		return ""
	}
	return "http://" + net.JoinHostPort(address.Addr().String(), "17850") + "/"
}
