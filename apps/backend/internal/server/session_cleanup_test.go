package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	ws "github.com/coder/websocket"
	gossh "golang.org/x/crypto/ssh"

	"github.com/charafzellou/buddy-ssh/apps/backend/internal/config"
	"github.com/charafzellou/buddy-ssh/apps/backend/internal/protocol"
	buddywebsocket "github.com/charafzellou/buddy-ssh/apps/backend/internal/websocket"
)

// None of these tests run in parallel: they inspect every goroutine in the
// process to find ones left behind by a session.

func TestSSHConnectionClosesWithWebSocket(t *testing.T) {
	endings := map[string]func(*testing.T, context.Context, *ws.Conn, *http.Server){
		"disconnect message": func(t *testing.T, ctx context.Context, connection *ws.Conn, _ *http.Server) {
			send(t, ctx, connection, protocol.DisconnectMessage{V: 1, Type: "DISCONNECT"})
			_, _ = readUntilMessage(ctx, connection, func(any) bool { return false })
		},
		"disconnect then socket drop": func(t *testing.T, ctx context.Context, connection *ws.Conn, _ *http.Server) {
			send(t, ctx, connection, protocol.DisconnectMessage{V: 1, Type: "DISCONNECT"})
			_ = connection.CloseNow()
		},
		"close handshake": func(_ *testing.T, _ context.Context, connection *ws.Conn, _ *http.Server) {
			go func() { _ = connection.Close(ws.StatusNormalClosure, "tab closed") }()
		},
		"abrupt socket close": func(_ *testing.T, _ context.Context, connection *ws.Conn, _ *http.Server) {
			_ = connection.CloseNow()
		},
		"second connect on the same socket": func(t *testing.T, ctx context.Context, connection *ws.Conn, _ *http.Server) {
			send(t, ctx, connection, protocol.ConnectMessage{V: 1, Type: "CONNECT"})
			// More frames than the gateway buffers, none of which it will read.
			for range 32 {
				_ = writeProtocolMessage(ctx, connection, protocol.PingMessage{V: 1, Type: "PING"})
			}
			go func() { _, _ = readUntilMessage(ctx, connection, func(any) bool { return false }) }()
		},
		"server shutdown": func(t *testing.T, ctx context.Context, connection *ws.Conn, httpServer *http.Server) {
			go func() { _, _ = readUntilMessage(ctx, connection, func(any) bool { return false }) }()
			if err := httpServer.Shutdown(ctx); err != nil {
				t.Errorf("Shutdown() error = %v", err)
			}
		},
	}

	for _, authMethod := range []string{"password", "keyboard-interactive"} {
		for name, end := range endings {
			t.Run(authMethod+"/"+name, func(t *testing.T) {
				target := startCleanupTarget(t, &gossh.ServerConfig{NoClientAuth: true}, nil)
				httpServer, url := startCleanupGateway(t, nil)
				ctx, connection := openSession(t, url, target, authMethod)
				if _, err := readUntilMessage(ctx, connection, isConnected); err != nil {
					t.Fatalf("read CONNECTED: %v", err)
				}

				end(t, ctx, connection, httpServer)

				target.waitClosed(t)
				waitNoSessionGoroutines(t)
			})
		}
	}
}

// The socket goes away while the server has not finished the connect. The
// server never answers, so only the gateway can end the connection.
func TestSSHConnectInProgressIsAbortedWithWebSocket(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	stalls := map[string]func(reached chan<- struct{}) (*gossh.ServerConfig, func(net.Conn)){
		"handshake": func(reached chan<- struct{}) (*gossh.ServerConfig, func(net.Conn)) {
			return nil, func(connection net.Conn) {
				reached <- struct{}{}
				_, _ = io.Copy(io.Discard, connection)
			}
		},
		"session channel": func(reached chan<- struct{}) (*gossh.ServerConfig, func(net.Conn)) {
			config := &gossh.ServerConfig{NoClientAuth: true}
			return config, func(connection net.Conn) {
				_, channels, requests, err := gossh.NewServerConn(connection, config)
				if err != nil {
					return
				}
				go gossh.DiscardRequests(requests)
				<-channels // never accepted
				reached <- struct{}{}
				for range channels {
				}
			}
		},
	}

	for _, authMethod := range []string{"password", "keyboard-interactive"} {
		for name, stall := range stalls {
			t.Run(authMethod+"/"+name, func(t *testing.T) {
				reached := make(chan struct{}, 1)
				config, serve := stall(reached)
				target := startCleanupTarget(t, config, serve)
				_, url := startCleanupGateway(t, nil)
				ctx, connection := openSession(t, url, target, authMethod)
				waitFor(t, reached, "the connect to reach the stall")
				// Frames the browser may queue while it is still connecting.
				for rows := 24; rows < 28; rows++ {
					send(t, ctx, connection, protocol.ResizeMessage{V: 1, Type: "RESIZE", Payload: protocol.ResizePayload{Cols: 80, Rows: rows}})
				}

				_ = connection.CloseNow()

				target.waitClosed(t)
				waitNoSessionGoroutines(t)
			})
		}
	}
}

func TestSSHPendingChallengeIsAbortedWithWebSocket(t *testing.T) {
	config := &gossh.ServerConfig{
		KeyboardInteractiveCallback: func(_ gossh.ConnMetadata, challenge gossh.KeyboardInteractiveChallenge) (*gossh.Permissions, error) {
			_, err := challenge("", "", []string{"Code:"}, []bool{true})
			return nil, err
		},
	}
	target := startCleanupTarget(t, config, nil)
	_, url := startCleanupGateway(t, nil)
	ctx, connection := openSession(t, url, target, "keyboard-interactive")
	if _, err := readUntilMessage(ctx, connection, func(message any) bool {
		status, ok := message.(protocol.StatusMessage)
		return ok && status.Payload.Challenge != nil
	}); err != nil {
		t.Fatalf("read challenge: %v", err)
	}

	_ = connection.CloseNow()

	target.waitClosed(t)
	waitNoSessionGoroutines(t)
}

// A dial that cannot be canceled succeeds after the socket has gone.
func TestSSHConnectFinishingAfterWebSocketClosedIsClosed(t *testing.T) {
	for _, authMethod := range []string{"password", "keyboard-interactive"} {
		t.Run(authMethod, func(t *testing.T) {
			dialing := make(chan struct{}, 1)
			release := make(chan struct{})
			target := startCleanupTarget(t, &gossh.ServerConfig{NoClientAuth: true}, nil)
			_, url := startCleanupGateway(t, func(network, address string, config *gossh.ClientConfig) (*gossh.Client, error) {
				dialing <- struct{}{}
				<-release
				return gossh.Dial(network, address, config)
			})
			_, connection := openSession(t, url, target, authMethod)
			waitFor(t, dialing, "the dial to start")

			_ = connection.CloseNow()
			time.Sleep(100 * time.Millisecond)
			close(release)

			target.waitClosed(t)
			waitNoSessionGoroutines(t)
		})
	}
}

type cleanupTarget struct {
	*integrationSSHServer
	closed chan struct{}
}

// startCleanupTarget runs the integration SSH server and reports when a
// connection to it ends. serve replaces the normal connection handling.
func startCleanupTarget(t *testing.T, config *gossh.ServerConfig, serve func(net.Conn)) *cleanupTarget {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	target := &cleanupTarget{
		integrationSSHServer: &integrationSSHServer{listener: listener},
		closed:               make(chan struct{}, 1),
	}
	if serve == nil {
		_, privateKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("GenerateKey() error = %v", err)
		}
		signer, err := gossh.NewSignerFromKey(privateKey)
		if err != nil {
			t.Fatalf("NewSignerFromKey() error = %v", err)
		}
		config.AddHostKey(signer)
		serve = func(connection net.Conn) { target.handleConnection(connection, config) }
	} else if config != nil {
		_, privateKey, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("GenerateKey() error = %v", err)
		}
		signer, err := gossh.NewSignerFromKey(privateKey)
		if err != nil {
			t.Fatalf("NewSignerFromKey() error = %v", err)
		}
		config.AddHostKey(signer)
	}

	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			<-done
			_ = connection.Close()
		}()
		serve(connection)
		target.closed <- struct{}{}
	}()

	return target
}

func (target *cleanupTarget) waitClosed(t *testing.T) {
	t.Helper()
	waitFor(t, target.closed, "the SSH server to see the connection close")
}

func waitFor(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()

	select {
	case <-signal:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// startCleanupGateway serves the backend the way main does, so Shutdown also
// closes the websockets.
func startCleanupGateway(t *testing.T, dial func(string, string, *gossh.ClientConfig) (*gossh.Client, error)) (*http.Server, string) {
	t.Helper()

	cfg := config.Config{
		Token:     "test-token",
		ReadLimit: 1 << 20,
		Keepalive: 50 * time.Millisecond,
	}
	gateway := newGateway(cfg)
	gateway.DialSSH = dial
	handler, err := newHandler(cfg, nil, nil, gateway)
	if err != nil {
		t.Fatalf("newHandler() error = %v", err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Config.RegisterOnShutdown(gateway.CloseAll)
	server.Start()
	t.Cleanup(server.Close)

	return server.Config, "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
}

// openSession sends INIT, AUTH and CONNECT.
func openSession(t *testing.T, url string, target *cleanupTarget, authMethod string) (context.Context, *ws.Conn) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	connection, _, err := ws.Dial(ctx, url, &ws.DialOptions{
		HTTPHeader:   http.Header{"Authorization": {"Bearer test-token"}, "Origin": {"http://localhost"}},
		Subprotocols: []string{buddywebsocket.SubprotocolMessagePack},
	})
	if err != nil {
		t.Fatalf("ws.Dial() error = %v", err)
	}
	t.Cleanup(func() { _ = connection.CloseNow() })

	auth := protocol.AuthMessage{V: 1, Type: "AUTH"}
	if authMethod == "password" {
		password := "unused"
		auth.Payload.Password = &password
	}
	send(t, ctx, connection, protocol.InitMessage{
		V:    1,
		Type: "INIT",
		Payload: protocol.InitPayload{
			AuthMethod: authMethod,
			HostKey:    protocol.InitPayloadHostKey{Mode: "first-use"},
			Target:     protocol.InitPayloadTarget{Host: target.Host(), Port: target.Port(), Username: "ops"},
			PTY:        protocol.InitPayloadPTY{Term: "xterm-256color", Cols: 80, Rows: 24},
		},
	})
	send(t, ctx, connection, auth)
	send(t, ctx, connection, protocol.ConnectMessage{V: 1, Type: "CONNECT"})

	return ctx, connection
}

func send(t *testing.T, ctx context.Context, connection *ws.Conn, message any) {
	t.Helper()

	if err := writeProtocolMessage(ctx, connection, message); err != nil {
		t.Fatalf("write %T: %v", message, err)
	}
}

func isConnected(message any) bool {
	_, ok := message.(protocol.ConnectedMessage)
	return ok
}

// waitNoSessionGoroutines fails if anything started for a session is still
// running: the session itself, its SSH client, relays or keepalive.
func waitNoSessionGoroutines(t *testing.T) {
	t.Helper()

	markers := []string{"(*gatewaySession)", "ssh.StartKeepalive", "crypto/ssh.(*Session).Wait", "crypto/ssh.NewClient(", "crypto/ssh.(*handshakeTransport)"}
	deadline := time.Now().Add(3 * time.Second)
	for {
		buffer := make([]byte, 1<<20)
		stacks := string(buffer[:runtime.Stack(buffer, true)])
		left := ""
		for _, stack := range strings.Split(stacks, "\n\n") {
			for _, marker := range markers {
				// The test SSH server's own goroutines are cleaned up later.
				if strings.Contains(stack, marker) && !strings.Contains(stack, "startCleanupTarget") && !strings.Contains(stack, "NewServerConn") {
					left = stack
				}
			}
		}
		if left == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("goroutine left behind:\n%s", left)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
