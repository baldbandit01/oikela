package resident

import (
	"context"
	"fmt"
	"io"

	"oikela/internal/proxmox"
)

// ProxyManagedWorkloadSSH supplies a byte stream to the controller's pinned
// OpenSSH session. Its target comes from the enrolled plan on both sides.
func ProxyManagedWorkloadSSH(ctx context.Context, dir string, input io.Reader, output io.Writer) error {
	var connection proxmox.ManagedHostConnection
	if err := readPrivateJSON(dir, managedHostConnectionFile, &connection); err != nil || connection.Origin == "" {
		return fmt.Errorf("the enrolled managed host connection is unavailable")
	}
	return connection.ProxyGuestSSH(ctx, input, output)
}
