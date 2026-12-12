//go:build linux

package proxmox

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type managedHostListener struct {
	Listen                                          string
	ControllerAddress                               netip.Addr
	HostCertificate, HostKey, ControllerCertificate []byte
}

func (c managedHostListener) tlsConfig() (*tls.Config, error) {
	peer, roots, err := managedPeerCertificate(c.ControllerCertificate)
	if err != nil {
		return nil, err
	}
	host, err := tls.X509KeyPair(c.HostCertificate, c.HostKey)
	if err != nil || len(host.Certificate) != 1 {
		return nil, fmt.Errorf("invalid managed network listener certificate")
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{host}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, VerifyConnection: verifyManagedPeer(peer)}, nil
}

func enrolledManagedRequest(r *http.Request, controller netip.Addr) bool {
	source, err := netip.ParseAddrPort(r.RemoteAddr)
	return err == nil && source.Addr() == controller && r.TLS != nil && len(r.TLS.VerifiedChains) == 1
}

func managedListenerHandler(controller netip.Addr, execute func(context.Context, io.Reader, io.Writer) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != managedHostRequestPath || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !enrolledManagedRequest(r, controller) || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "Managed controller connection denied", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "Invalid managed network request", http.StatusBadRequest)
			return
		}
		// Once accepted, the local operation outlives its connection. Its
		// own deadline and recovery timer bound the resulting native change.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 4*time.Minute)
		defer cancel()
		var result bytes.Buffer
		if err := execute(ctx, bytes.NewReader(body), &result); err != nil {
			http.Error(w, "Managed network request rejected or awaiting reconciliation", http.StatusConflict)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(result.Bytes())
	})
}

// ListenManagedHost serves the fixed protocol on an installer-selected
// private address with one pinned controller identity and source address.
func ListenManagedHost(ctx context.Context, configPath string) error {
	if os.Geteuid() != 0 || !filepath.IsAbs(configPath) {
		return fmt.Errorf("managed network listening requires a private root-installed configuration")
	}
	info, err := os.Lstat(configPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 64<<10 {
		return fmt.Errorf("invalid managed host listener configuration")
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != 0 {
		return fmt.Errorf("managed host listener configuration must belong to root")
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	var config managedHostListener
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return fmt.Errorf("invalid managed host listener settings")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return fmt.Errorf("unexpected managed host listener settings")
	}
	address, err := netip.ParseAddrPort(config.Listen)
	if err != nil || !address.Addr().Is4() || (!address.Addr().IsPrivate() && !address.Addr().IsLoopback()) || address.Port() == 0 ||
		!config.ControllerAddress.Is4() || (!config.ControllerAddress.IsPrivate() && !config.ControllerAddress.IsLoopback()) {
		return fmt.Errorf("the managed listener and controller require exact private IPv4 addresses")
	}
	tlsConfig, err := config.tlsConfig()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", address.String())
	if err != nil {
		return err
	}
	defer listener.Close()
	routes := http.NewServeMux()
	routes.Handle(managedHostRequestPath, managedListenerHandler(config.ControllerAddress, ServeManagedHostRequest))
	routes.Handle(managedSSHPath, managedSSHHandler(config.ControllerAddress, connectManagedGuestSSH))
	server := &http.Server{TLSConfig: tlsConfig, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 4*time.Minute + 10*time.Second,
		IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8 << 10, Handler: routes}
	stopped := make(chan struct{})
	shutdownDone := make(chan struct{})
	defer close(stopped)
	go func() {
		defer close(shutdownDone)
		select {
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 4*time.Minute+10*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdown)
		case <-stopped:
		}
	}()
	err = server.Serve(tls.NewListener(listener, tlsConfig))
	if ctx.Err() != nil {
		<-shutdownDone
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
