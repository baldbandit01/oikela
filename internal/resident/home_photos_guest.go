package resident

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

var errPhotosRoutesUnreadable = errors.New("Oikela couldn't read your home's access settings. Your existing Photos data was kept. Use the button below to try again. If this happens again, get help checking your home's access settings.")

const photosRouteReadMarker = "OIKELA_PHOTOS_ROUTE_READ_ERROR"

// Keep only the beginning of guest stderr. The route marker is emitted before
// any later work; a noisy guest must not make the controller retain its logs.
type photosStderr struct{ first []byte }

func (capture *photosStderr) Write(p []byte) (int, error) {
	if room := 16<<10 - len(capture.first); room > 0 {
		capture.first = append(capture.first, p[:min(len(p), room)]...)
	}
	return len(p), nil
}

func (capture *photosStderr) String() string { return string(capture.first) }

func photosRouteResult(err error, stderr string) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 77 {
		for _, line := range strings.Split(stderr, "\n") {
			if line == photosRouteReadMarker {
				return errPhotosRoutesUnreadable
			}
		}
	}
	return err
}

func photosGuestError(err error, fallback string) error {
	if errors.Is(err, errPhotosRoutesUnreadable) {
		return errPhotosRoutesUnreadable
	}
	return fmt.Errorf("%s: %w", fallback, err)
}

func runPhotosConnect(ctx context.Context, args []string, operation, script string) error {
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
		return fmt.Errorf("unexpected Oikela workload configuration executable")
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
	if err := writeCaptureEntry(archive, "connect.sh", []byte(script)); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	stage := fmt.Sprintf(`set -euo pipefail
umask 077
cd /opt/oikela-household
test "$(cat operation)" = '%s'
scratch=$(mktemp -d /opt/oikela-household/.photos-connect.XXXXXX)
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 1' HUP INT TERM
tar -xf - -C "$scratch" -- oikela connect.sh
test "$(sha256sum <"$scratch/oikela" | cut -d' ' -f1)" = %s
OIKELA_CONNECT="$scratch/oikela" bash "$scratch/connect.sh"
`, operation, hex.EncodeToString(hash.Sum(nil)))
	command := exec.CommandContext(ctx, "ssh", append(args, "sudo -n bash -c '"+strings.ReplaceAll(stage, "'", "'\\''")+"'")...)
	command.Stdin = &packet
	var stderr photosStderr
	command.Stderr = &stderr
	return photosRouteResult(command.Run(), stderr.String())
}
