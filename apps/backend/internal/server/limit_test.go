package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ws "github.com/coder/websocket"

	"github.com/charafzellou/buddy-ssh/apps/backend/internal/config"
)

func TestMaxConnectionsRejectsExtraWebSockets(t *testing.T) {
	t.Parallel()

	handler, err := NewHandler(config.Config{Token: "test-token", ReadLimit: 1 << 20, MaxConnections: 1}, nil, nil)
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dial := func() (*ws.Conn, *http.Response, error) {
		return ws.Dial(ctx, "ws"+strings.TrimPrefix(httpServer.URL, "http")+"/ws", &ws.DialOptions{
			HTTPHeader: http.Header{
				"Authorization": {"Bearer test-token"},
				"Origin":        {"http://localhost"},
			},
		})
	}

	first, _, err := dial()
	if err != nil {
		t.Fatalf("first Dial() error = %v", err)
	}

	second, response, err := dial()
	if err == nil {
		_ = second.CloseNow()
		t.Fatal("second Dial() succeeded beyond the limit")
	}
	if response == nil || response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second Dial() response = %v, want 503", response)
	}

	// Closing a connection frees its slot.
	_ = first.Close(ws.StatusNormalClosure, "")
	for {
		third, _, err := dial()
		if err == nil {
			_ = third.CloseNow()
			return
		}
		if ctx.Err() != nil {
			t.Fatalf("no slot was freed: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
