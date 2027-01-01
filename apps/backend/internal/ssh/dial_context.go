package ssh

import (
	"context"
	"net"

	gossh "golang.org/x/crypto/ssh"
)

// ContextDialer is ssh.Dial that gives up when ctx ends, both while opening the
// TCP connection and during the SSH handshake. ctx has no effect on a client
// that has already been returned.
func ContextDialer(ctx context.Context) DialFunc {
	return func(network string, addr string, config *ClientConfig) (*gossh.Client, error) {
		dialer := net.Dialer{Timeout: config.Timeout}
		connection, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}

		stop := context.AfterFunc(ctx, func() { _ = connection.Close() })
		clientConn, channels, requests, err := gossh.NewClientConn(connection, addr, config)
		if !stop() {
			_ = connection.Close()
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}

		return gossh.NewClient(clientConn, channels, requests), nil
	}
}
