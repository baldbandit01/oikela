//go:build oikela_management_research

package resident

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func researchManagementOrigin(domain, origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() != "manage."+domain || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 || port == 443 {
			return false
		}
	} else if u.Host != "manage."+domain {
		return false
	}
	return u.String() == origin
}

func validateResearchManagementAccess(config managementResearchConfig) error {
	address, err := netip.ParseAddrPort(config.BindAddress)
	private := err == nil && (address.Addr().IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(address.Addr()))
	if !private || address.Addr().IsLoopback() || address.Addr().Zone() != "" || address.Port() == 0 {
		return fmt.Errorf("choose the server's reviewed private network address; public, wildcard and loopback addresses are not household access options")
	}
	u, err := url.Parse(config.Origin)
	if err != nil {
		return err
	}
	port := "443"
	if u.Port() != "" {
		port = u.Port()
	}
	if port != strconv.Itoa(int(address.Port())) {
		return fmt.Errorf("the secure web address and server port must agree")
	}
	if config.Access != "" && config.Access != "home" && config.Access != "home-and-away" {
		return fmt.Errorf("choose use at home or use at home and away")
	}
	if config.Access == "home-and-away" && !config.AwayApproved {
		return fmt.Errorf("approve private device connectivity before enabling away access")
	}
	if (config.ManagementID == "") != (config.ManagementSecret == "") {
		return fmt.Errorf("the dedicated management sign-in client needs recovery")
	}
	return nil
}

// The interface describes intended accessibility, not deployment technology.
// Approval requests private enrollment; it is never evidence that a device's
// actual DNS, route, TLS or administrator sign-in has been verified.
func ChooseManagementAccessResearch(input io.Reader, output io.Writer) (string, bool, error) {
	in := bufio.NewReader(input)
	fmt.Fprintln(output, "Where would you like to manage your home?")
	fmt.Fprintln(output, "  1. At home — use devices connected to your home's network (recommended).")
	fmt.Fprintln(output, "  2. At home and away — connect approved devices privately when you are elsewhere.")
	fmt.Fprintln(output, "If your server is hosted elsewhere, Oikela will guide a private connection to that server. Its location does not require internet-facing administration.")
	fmt.Fprint(output, "Choose [1]: ")
	line, err := in.ReadString('\n')
	if err != nil {
		return "", false, err
	}
	switch strings.TrimSpace(line) {
	case "", "1":
		return "home", false, nil
	case "2":
		fmt.Fprint(output, "Allow Oikela to enroll approved devices in a private connection to this home? [yes/no, default no]: ")
		line, err := in.ReadString('\n')
		if err != nil {
			return "", false, err
		}
		if strings.TrimSpace(strings.ToLower(line)) != "yes" {
			return "", false, fmt.Errorf("private device connectivity was not approved; no access change was made")
		}
		return "home-and-away", true, nil
	default:
		return "", false, fmt.Errorf("choose 1 or 2; no access change was made")
	}
}

func PrintManagementHandoffResearch(output io.Writer, origin, claim string) {
	fmt.Fprintf(output, "Open %s on your phone or another device connected to this server's private network.\n", origin)
	if claim != "" {
		fmt.Fprintf(output, "To continue setup, enter the one-time code shown here: %s\n", claim)
	}
	fmt.Fprintln(output, "Setup is saved on the server. You can close this installer and continue from another authorized device.")
}

func ChooseAndSaveManagementAccessResearch(dir string, input io.Reader, output io.Writer) error {
	var config managementResearchConfig
	if err := readPrivateJSON(dir, managementResearchFile, &config); err != nil {
		return err
	}
	access, approved, err := ChooseManagementAccessResearch(input, output)
	if err != nil {
		return err
	}
	lock, err := claimLock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	var current managementResearchConfig
	if err := readPrivateJSON(dir, managementResearchFile, &current); err != nil {
		return err
	}
	if current != config {
		return fmt.Errorf("the saved access settings changed; review them again before continuing")
	}
	config.Access, config.AwayApproved = access, approved
	if err := validateResearchManagementAccess(config); err != nil {
		return err
	}
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	if err := atomicWrite(filepath.Join(dir, managementResearchFile), data); err != nil {
		return err
	}
	if approved {
		fmt.Fprintln(output, "Your private connection request is saved. Away access still needs device enrollment and a successful access check.")
	} else {
		fmt.Fprintln(output, "Your choice is saved. Management stays on the server's private network.")
	}
	return nil
}

// An actual private TLS listener for the isolated research build. The normal
// loopback service can continue separately for technical rescue. No resolver,
// firewall, connectivity provider, public port or certificate service is altered.
func ServeManagementResearch(ctx context.Context, c *Controller, output io.Writer) error {
	p, err := openProvider(c.dir)
	if err != nil {
		return err
	}
	defer func() { p.cancel(); p.jobs.Wait() }()
	m, err := newManagementResearch(c, p)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", m.bind)
	if err != nil {
		return fmt.Errorf("Oikela could not open the reviewed private address: %w", err)
	}
	defer listener.Close()
	rescueListener, err := net.Listen("tcp4", "127.0.0.1:18794")
	if err != nil {
		return fmt.Errorf("independent loopback rescue could not start: %w", err)
	}
	defer rescueListener.Close()
	rescueCSRF, err := secret()
	if err != nil {
		return err
	}
	rescueHandler := handlerWithIdentity(c, p, newIdentityAccess(c), rescueListener.Addr().String(), "", rescueCSRF, "", nil)
	rescue := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Do not offer a weaker, parallel claim ceremony on the rescue listener.
		if r.URL.Path == "/claim" {
			http.NotFound(w, r)
			return
		}
		rescueHandler.ServeHTTP(w, r)
	}), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 30 * time.Second}
	server := &http.Server{Handler: m, TLSConfig: m.tls, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 30 * time.Second}
	defer func() {
		closing, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(closing)
		_ = rescue.Shutdown(closing)
	}()
	PrintManagementHandoffResearch(output, m.origin, "")
	scheduleDone := make(chan struct{})
	go func() { defer close(scheduleDone); p.backupSchedule(m.access) }()
	defer func() { p.cancel(); <-scheduleDone }()
	failures := make(chan error, 2)
	go func() { failures <- rescue.Serve(rescueListener) }()
	go func() { failures <- server.ServeTLS(listener, "", "") }()
	select {
	case <-ctx.Done():
		return nil
	case err := <-failures:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}
