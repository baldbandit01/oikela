package proxmox

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/gorilla/websocket"
)

const managedSSHPath = "/v1/managed-workload-ssh"

type managedSSHStream struct {
	conn    *websocket.Conn
	message io.Reader
}

func (s *managedSSHStream) Read(p []byte) (int, error) {
	for {
		if s.message == nil {
			kind, reader, err := s.conn.NextReader()
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				return 0, io.EOF
			}
			if err != nil {
				return 0, err
			}
			if kind != websocket.BinaryMessage {
				return 0, fmt.Errorf("unexpected workload SSH data")
			}
			s.message = reader
		}
		n, err := s.message.Read(p)
		if err == io.EOF {
			s.message = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (s *managedSSHStream) Write(p []byte) (int, error) {
	if err := s.conn.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// ProxyGuestSSH transports the guest's own pinned SSH session. The host
// resolves the exact authorized VM and port itself.
func (c ManagedHostConnection) ProxyGuestSSH(ctx context.Context, input io.Reader, output io.Writer) error {
	if _, err := PlanManagedSegment(c.Intent.Node, c.Intent.Operation, c.Intent.Allocation, nil, nil); err != nil {
		return err
	}
	origin, tlsConfig, err := c.transportIdentity()
	if err != nil {
		return err
	}
	origin.Scheme, origin.Path = "wss", managedSSHPath
	dialer := websocket.Dialer{TLSClientConfig: tlsConfig, HandshakeTimeout: 8 * time.Second}
	conn, response, err := dialer.DialContext(ctx, origin.String(), nil)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return fmt.Errorf("managed workload SSH tunnel could not connect: %w", err)
	}
	defer conn.Close()
	conn.SetReadLimit(64 << 10)
	if err := conn.WriteJSON(c.Intent); err != nil {
		return err
	}
	stream := &managedSSHStream{conn: conn}
	done := make(chan error, 2)
	go func() { _, err := io.Copy(stream, input); done <- err }()
	go func() { _, err := io.Copy(output, stream); done <- err }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-done:
		return err
	}
}
