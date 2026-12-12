package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"oikela/internal/proxmox"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"oikela/brand"
)

const residentPort = 18794

var sshTarget = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@-]*$`)

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// This script executes in the controller guest over the operator's pinned SSH
// connection. It never connects to the hypervisor.
const installResidentGuest = `
set -eu
umask 077
test "$(uname -s):$(uname -m)" = Linux:x86_64 ||
  { echo "This enrollment bundle requires a Linux AMD64 controller." >&2; exit 1; }
if command -v pveversion >/dev/null 2>&1 || test -x /usr/bin/pveversion || test -d /etc/pve; then
  echo "Select the controller guest's SSH address." >&2
  exit 1
fi
base=$HOME/.local/share/oikela/controller
units=$HOME/.config/systemd/user
unit=$units/oikela-controller.service
case "$base" in
  *[!a-zA-Z0-9_./-]*) echo "The controller service path contains unsupported characters." >&2; exit 1 ;;
esac
mkdir -p -- "$base" "$units"
exec 9>"$base/enroll.lock"
flock -x 9
stage=$(mktemp -d "$base/.install.XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
tar -xf - -C "$stage"
test ! -L "$base/state"
mkdir -m 0700 -- "$base/state" 2>/dev/null || test -d "$base/state"
if test -z "${2:-}" && test -n "${1:-}" && test ! -e "$base/state/storage-preferences.json"; then
  printf '%s\n' "$1" > "$stage/storage-preferences.json"
  ln -- "$stage/storage-preferences.json" "$base/state/storage-preferences.json"
fi

if test ! -f "$base/oikela"; then
  if test -e "$unit" || test -L "$unit"; then
    echo "An existing Oikela service needs review." >&2
    exit 1
  fi
  if test -e "$base/brand" || test -L "$base/brand"; then
    cmp -s "$stage/brand/css/tokens.css" "$base/brand/css/tokens.css" ||
      { echo "Existing controller assets need review." >&2; exit 1; }
  else
    mv -T -- "$stage/brand" "$base/brand"
  fi
  mv -T -- "$stage/oikela" "$base/oikela"
fi
if test -f "$stage/oikela" && ! cmp -s "$stage/oikela" "$base/oikela" && test -z "${2:-}"; then
  echo "A different Oikela binary is already enrolled." >&2
  exit 1
fi
cat >"$stage/controller.service" <<UNIT
[Unit]
Description=Oikela controller

[Service]
ExecStart=$base/oikela resident --state $base/state --brand $base/brand --port 18794 serve
Restart=on-failure
NoNewPrivileges=yes

[Install]
WantedBy=default.target
UNIT
if test -e "$unit" || test -L "$unit"; then
  test ! -L "$unit" && cmp -s "$stage/controller.service" "$unit" ||
    { echo "An existing Oikela service differs from the enrollment configuration." >&2; exit 1; }
else
  mv -- "$stage/controller.service" "$unit"
fi
account=$(id -un)
if test "$(loginctl show-user "$account" --property=Linger --value)" != yes; then
  sudo -n loginctl enable-linger "$account" >&2
fi
XDG_RUNTIME_DIR=/run/user/$(id -u)
export XDG_RUNTIME_DIR
if test -f "$stage/oikela" && ! cmp -s "$stage/oikela" "$base/oikela"; then
  test -f "$base/oikela" && test ! -L "$base/oikela" ||
    { echo "The existing controller executable needs review." >&2; exit 1; }
  test ! -L "$base/state/claim.lock" ||
    { echo "The controller claim lock needs review." >&2; exit 1; }
  exec 8<>"$base/state/claim.lock"
  flock -x 8
  case "${2:-}" in
    refresh-unclaimed)
      test ! -e "$base/state/recovery.sha256" && test ! -L "$base/state/recovery.sha256" ||
        { echo "The controller already has an administrator. This refresh is only for unclaimed controllers." >&2; exit 1; }
      expected_status=200
      ;;
    refresh-claimed)
      test -f "$base/state/recovery.sha256" && test ! -L "$base/state/recovery.sha256" ||
        { echo "The controller has no verified administrator state." >&2; exit 1; }
      "$stage/oikela" resident --state "$base/state" refresh-idle
      expected_status=303
      ;;
    *) echo "Unknown controller refresh mode." >&2; exit 1 ;;
  esac
  backup=$base/.previous-unclaimed-oikela
  ln -- "$base/oikela" "$backup" ||
    { echo "An earlier controller refresh needs review." >&2; exit 1; }
  if mv -T -- "$stage/oikela" "$base/oikela" &&
    systemctl --user restart oikela-controller.service >&2 &&
    "$base/oikela" resident --state "$base/state" "refresh-http-$expected_status"
  then
    rm -- "$backup"
    if test "$expected_status" = 303; then
      echo "Updated the claimed controller and verified its service. Existing administrator and enrollment state preserved." >&2
    else
      echo "Updated the unclaimed controller and verified its claim page." >&2
    fi
  else
    mv -T -- "$backup" "$base/oikela" &&
      systemctl --user restart oikela-controller.service >&2 ||
      { echo "Automatic rollback could not be completed; inspect the controller service." >&2; exit 1; }
    echo "The update failed. Restored the previous controller executable." >&2
    exit 1
  fi
  flock -u 8
  exec 8>&-
fi
systemctl --user daemon-reload >&2
systemctl --user enable --now oikela-controller.service >&2
systemctl --user is-active --quiet oikela-controller.service
"$base/oikela" resident --state "$base/state" prepare-claim
`

func runControllerEnrollment(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("enroll", flag.ContinueOnError)
	target := flags.String("controller", "", "use an existing controller guest with trusted SSH")
	refresh := flags.Bool("refresh-unclaimed", false, "update a previously enrolled controller that has no administrator")
	refreshClaimed := flags.Bool("refresh-claimed", false, "update the claimed controller in place and preserve its state")
	resume := flags.String("resume", "", "resume the browser handoff using the saved controller enrollment directory")

	binary := flags.String("binary", "", "verified Linux AMD64 controller executable")
	sshForwardPort := flags.Int("ssh-forward-port", 0, "local port forwarding SSH to the private controller guest")
	trustedHostKey := flags.String("trusted-host-key", "", "verified guest Ed25519 public host key file for interrupted enrollment")
	providerCA := flags.String("provider-ca", "", "PEM certificate authority for the selected Proxmox site")
	host := flags.Bool("proxmox-host", false, "explain forwarding the browser handoff from the Proxmox host")
	assetDir := flags.String("brand", "", "override bundled Oikela brand assets")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *sshForwardPort < 0 || *sshForwardPort > 65535 || *sshForwardPort == residentPort || (*sshForwardPort != 0 && (*target != "" || *host)) ||
		(*refresh && *refreshClaimed) || ((*trustedHostKey != "" || *refresh || *refreshClaimed) && *resume == "") || flags.NArg() != 0 || (*target != "" && !sshTarget.MatchString(*target)) || (*target != "" && *resume != "") {
		return fmt.Errorf("usage: oikela enroll [--controller SSH_ALIAS | --resume DIRECTORY] [--binary LINUX_AMD64_BINARY] [--trusted-host-key PUBLIC_KEY_FILE] [--ssh-forward-port PORT] [--refresh-unclaimed | --refresh-claimed]")
	}
	if *binary == "" {
		if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
			return fmt.Errorf("provide the verified Linux AMD64 executable with --binary")
		}
		var err error
		*binary, err = os.Executable()
		if err != nil {
			return err
		}
	}
	if *host {
		if runtime.GOOS != "linux" || os.Geteuid() != 0 {
			return fmt.Errorf("Proxmox host enrollment needs a root shell on the Proxmox node")
		}
		if _, err := os.Stat("/etc/pve"); err != nil {
			return fmt.Errorf("Proxmox host enrollment needs the local Proxmox configuration")
		}
		if *providerCA == "" {
			*providerCA = "/etc/pve/pve-root-ca.pem"
		}

	}
	var ca []byte
	if *providerCA != "" && *resume == "" {
		var err error
		ca, err = os.ReadFile(*providerCA)
		if err != nil || len(ca) == 0 || len(ca) > 64<<10 {
			return fmt.Errorf("could not read the Proxmox CA PEM file")
		}
	}
	bundle, err := controllerBundle(*binary, *assetDir)
	if err != nil {
		return err
	}
	var options []string
	var storage proxmox.EnrollmentPreferences
	if *target == "" {
		var err error
		*target, options, err = freshController(ctx, *resume, os.Stdin, os.Stdout, ca, *trustedHostKey, *sshForwardPort, &storage)
		if err != nil {
			return err
		}
	}
	preferences := ""
	if storage.Node != "" {
		var err error
		data, err := json.Marshal(storage)
		if err != nil {
			return err
		}
		preferences = string(data)
	}
	action := ""
	if *refresh {
		action = "refresh-unclaimed"
	} else if *refreshClaimed {
		action = "refresh-claimed"
	}
	install := controllerSSH(ctx, options, "--", *target,
		"sh -c "+shellQuote(installResidentGuest)+" oikela "+shellQuote(preferences)+" "+shellQuote(action))
	install.Stdin = bytes.NewReader(bundle)
	install.Stderr = os.Stderr
	output, err := install.Output()
	if err != nil {
		return fmt.Errorf("controller guest enrollment failed: %w", err)
	}
	claim := strings.TrimSpace(string(output))
	if claim != "" {
		if decoded, err := hex.DecodeString(claim); err != nil || (len(decoded) != 16 && len(decoded) != 32) {
			return fmt.Errorf("the controller returned an invalid claim response")
		}
	}
	return openControllerTunnel(ctx, *target, claim, options, *host)
}

func controllerBundle(binary, assetDir string) ([]byte, error) {
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	if err := appendControllerFile(writer, os.DirFS(filepath.Dir(binary)), filepath.Base(binary), "oikela", 0755); err != nil {
		return nil, err
	}
	var assets fs.FS = brand.ControllerAssets
	prefix := "dist/"
	if assetDir != "" {
		assets = os.DirFS(assetDir)
		prefix = ""
	}
	for _, asset := range []string{"css/tokens.css", "fonts/outfit.woff2", "fonts/dm-sans.woff2",
		"fonts/outfit-OFL.txt", "fonts/dm-sans-OFL.txt", "logos/horizontal-color.svg", "logos/horizontal-dark.svg"} {
		if err := appendControllerFile(writer, assets, prefix+asset, "brand/"+asset, 0644); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func appendControllerFile(writer *tar.Writer, sourceFS fs.FS, source, name string, mode int64) error {
	file, err := sourceFS.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return fmt.Errorf("invalid enrollment bundle file %s", source)
	}
	if err := writer.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: info.Size()}); err != nil {
		return err
	}
	_, err = io.CopyN(writer, file, info.Size())
	return err
}

func controllerSSH(ctx context.Context, options []string, args ...string) *exec.Cmd {
	base := []string{"-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes",
		"-o", "ForwardAgent=no", "-o", "ConnectTimeout=10", "-o", "ControlMaster=no", "-o", "ControlPath=none"}
	return exec.CommandContext(ctx, "ssh", append(append(base, options...), args...)...)
}

func openControllerTunnel(ctx context.Context, target string, claim string, options []string, onProxmox bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	address := "127.0.0.1:" + strconv.Itoa(residentPort)
	forward := address + ":127.0.0.1:" + strconv.Itoa(residentPort)
	tunnel := controllerSSH(ctx, options, "-o", "ExitOnForwardFailure=yes", "-L", forward, "--", target,
		"printf '%s\\n' oikela-tunnel-ready; cat >/dev/null")
	tunnel.Stderr = os.Stderr
	input, err := tunnel.StdinPipe()
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := tunnel.StdoutPipe()
	if err != nil {
		return err
	}
	if err := tunnel.Start(); err != nil {
		return err
	}
	ready := make(chan bool, 1)
	go func() {
		line, err := bufio.NewReader(output).ReadString('\n')
		ready <- err == nil && strings.TrimSpace(line) == "oikela-tunnel-ready"
	}()
	select {
	case ok := <-ready:
		if !ok {
			cancel()
			_ = tunnel.Wait()
			return fmt.Errorf("could not establish the trusted browser tunnel")
		}
	case <-time.After(20 * time.Second):
		cancel()
		_ = tunnel.Wait()
		return fmt.Errorf("timed out opening the trusted browser tunnel")
	case <-ctx.Done():
		_ = tunnel.Wait()
		return ctx.Err()
	}
	if err := checkControllerTunnel(ctx, address); err != nil {
		cancel()
		_ = tunnel.Wait()
		return err
	}
	printBrowserHandoff(os.Stdout, address, claim, onProxmox)
	err = tunnel.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func printBrowserHandoff(out io.Writer, address, claim string, onProxmox bool) {
	if onProxmox {
		fmt.Fprintln(out, "The setup page is ready on this Proxmox host.")
		fmt.Fprintln(out, "If your browser is on another computer, use an existing trusted forward to this host, or open one now.")
		fmt.Fprintf(out, "Termius local forward: bind %s, intermediate host this Proxmox node, destination %s on Proxmox.\n", address, address)
		fmt.Fprintln(out, "In Termius, enter 127.0.0.1 as the destination address and 18794 as the destination port.")
		fmt.Fprintf(out, "OpenSSH alternative: ssh -N -o HostKeyAlgorithms=ssh-ed25519 -o ExitOnForwardFailure=yes -L %s:%s root@PROXMOX-HOST\n", address, address)
	} else {
		fmt.Fprintln(out, "The setup page is ready in the browser on this computer.")
	}
	if claim != "" {
		fmt.Fprintf(out, "Open http://%s/claim\nOne-time claim code (expires in 15 minutes): %s\n", address, claim)
	} else {
		fmt.Fprintf(out, "Open http://%s/proxmox and sign in as admin.\n", address)
	}
	fmt.Fprintln(out, "Keep this command open while using the browser.")
}

func checkControllerTunnel(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/claim", nil)
	if err != nil {
		return err
	}
	client := &http.Client{
		Timeout:       2 * time.Second,
		Transport:     &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	for {
		response, err := client.Do(request)
		if err == nil {
			_ = response.Body.Close()
			if response.Header.Get("X-Oikela-Controller") == "resident" &&
				(response.StatusCode == http.StatusOK || response.StatusCode == http.StatusSeeOther) {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the SSH tunnel opened but the controller web app did not respond")
		case <-time.After(250 * time.Millisecond):
		}
	}
}
