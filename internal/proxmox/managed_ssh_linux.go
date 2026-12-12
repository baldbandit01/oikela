//go:build linux

package proxmox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

func managedSSHHandler(controller netip.Addr, connect func(context.Context, ManagedHostIntent) (net.Conn, time.Time, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RawQuery != "" || !enrolledManagedRequest(r, controller) || r.Header.Get("Origin") != "" {
			http.Error(w, "Managed workload connection denied", http.StatusForbidden)
			return
		}
		upgrader := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
		socket, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer socket.Close()
		socket.SetReadLimit(4096)
		_ = socket.SetReadDeadline(time.Now().Add(5 * time.Second))
		var intent ManagedHostIntent
		if err := socket.ReadJSON(&intent); err != nil {
			return
		}
		_, err = PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil)
		if err != nil || intent.VMID < 100 || intent.VMID > 999999999 {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		guest, deadline, err := connect(ctx, intent)
		cancel()
		if err != nil {
			_ = socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "Workload SSH connection unavailable"), time.Now().Add(time.Second))
			return
		}
		defer guest.Close()
		socket.SetReadLimit(64 << 10)
		_ = socket.SetReadDeadline(deadline)
		_ = socket.SetWriteDeadline(deadline)
		_ = guest.SetDeadline(deadline)
		stream := &managedSSHStream{conn: socket}
		done := make(chan struct{}, 2)
		go func() { _, _ = io.Copy(guest, stream); done <- struct{}{} }()
		go func() { _, _ = io.Copy(stream, guest); done <- struct{}{} }()
		<-done
		_ = socket.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	})
}

func connectManagedGuestSSH(ctx context.Context, intent ManagedHostIntent) (net.Conn, time.Time, error) {
	var noDeadline time.Time
	lock, err := openManagedJournal()
	if err != nil {
		return nil, noDeadline, err
	}
	defer lock.Close()
	if err := requireManagedAuthorization(intent); err != nil {
		return nil, noDeadline, err
	}
	record, err := loadManagedRecord("operation.json")
	if err != nil || record.Intent != intent || (record.Phase != "awaiting-access" && record.Phase != "kept") {
		return nil, noDeadline, fmt.Errorf("the authorized managed workload is not awaiting verification")
	}
	if record.Phase != "kept" {
		boot, bootErr := managedHostBoot()
		uptime, clockErr := managedHostUptime()
		if bootErr != nil || clockErr != nil || boot != record.BootID || !time.Now().Before(record.Deadline) || uptime >= record.BootDeadline {
			return nil, noDeadline, fmt.Errorf("the managed network verification window has ended")
		}
		if err := requireManagedProviderLock(record); err != nil {
			return nil, noDeadline, err
		}
	}
	if err := verifyManagedGuestAttachment(ctx, record); err != nil {
		return nil, noDeadline, err
	}
	plan := record.Plan
	deadline := record.Deadline
	if record.Phase == "kept" {
		deadline = time.Now().Add(30 * time.Minute)
	}
	dialer := net.Dialer{Timeout: 3 * time.Second, LocalAddr: &net.TCPAddr{IP: net.IP(plan.Gateway.AsSlice())}}
	guest, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort(plan.Household.String(), "22"))
	return guest, deadline, err
}

func verifyManagedGuestAttachment(ctx context.Context, record managedHostRecord) error {
	intent := record.Intent
	plan, err := PlanManagedSegment(intent.Node, intent.Operation, intent.Allocation, nil, nil)
	if err != nil || plan != record.Plan {
		return fmt.Errorf("the recorded managed workload network differs from its reviewed plan")
	}
	var config struct{ Description, Net0, IPConfig0 string }
	path := "/nodes/" + intent.Node + "/qemu/" + strconv.Itoa(intent.VMID)
	if err := pveHostJSON(ctx, hostCommand, &config, "get", path+"/config"); err != nil {
		return err
	}
	if config.Description != "Oikela operation "+intent.Operation ||
		!managedSetting(config.Net0, "bridge="+plan.VNet) ||
		!managedSetting(config.IPConfig0, "ip="+netip.PrefixFrom(plan.Household, plan.Subnet.Bits()).String()) ||
		!managedSetting(config.IPConfig0, "gw="+plan.Gateway.String()) {
		return fmt.Errorf("the workload ownership, address or managed attachment changed")
	}
	var status struct{ Status string }
	if err := pveHostJSON(ctx, hostCommand, &status, "get", path+"/status/current"); err != nil || status.Status != "running" {
		return fmt.Errorf("the authorized managed workload is not running")
	}
	raw, err := hostCommand(ctx, "ip", "-j", "-4", "route", "get", plan.Household.String())
	var routes []struct{ Dev string }
	if err != nil || json.Unmarshal(raw, &routes) != nil || len(routes) != 1 || routes[0].Dev != plan.VNet {
		return fmt.Errorf("the managed workload address does not route through its reviewed segment")
	}
	return nil
}

func managedSetting(input, expected string) bool {
	for _, field := range strings.Split(input, ",") {
		if field == expected {
			return true
		}
	}
	return false
}
