package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"testing"
	"time"

	gossh "golang.org/x/crypto/ssh"
)

// OpenSSH answers keepalive@openssh.com with SSH_MSG_REQUEST_FAILURE. Any reply
// proves the peer is alive, so the keepalive loop must carry on.
func TestStartKeepaliveAcceptsFailureReply(t *testing.T) {
	t.Parallel()

	client, requests := dialFailureReplyServer(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	results := StartKeepalive(ctx, client, 10*time.Millisecond, time.Minute, nil, nil)

	for received := 0; received < 3; received++ {
		select {
		case <-requests:
		case err := <-results:
			t.Fatalf("keepalive loop stopped after %d requests: %v", received, err)
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for keepalive request")
		}
	}
}

func dialFailureReplyServer(t *testing.T) (*gossh.Client, <-chan struct{}) {
	t.Helper()

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	signer, err := gossh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatalf("NewSignerFromKey() error = %v", err)
	}
	serverConfig := &gossh.ServerConfig{NoClientAuth: true}
	serverConfig.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	requests := make(chan struct{}, 16)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		_, channels, globalRequests, err := gossh.NewServerConn(connection, serverConfig)
		if err != nil {
			return
		}
		go func() {
			for channel := range channels {
				_ = channel.Reject(gossh.Prohibited, "no channels")
			}
		}()
		for request := range globalRequests {
			_ = request.Reply(false, nil)
			select {
			case requests <- struct{}{}:
			default:
			}
		}
	}()

	client, err := gossh.Dial("tcp", listener.Addr().String(), &gossh.ClientConfig{
		User:            "ops",
		HostKeyCallback: gossh.FixedHostKey(signer.PublicKey()),
		Timeout:         5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	return client, requests
}
