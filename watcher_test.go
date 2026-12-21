package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nhooyr.io/websocket"
)

func TestWatcherHub_AddRemoveWatch(t *testing.T) {
	hub := newWatcherHub()
	defer hub.close()

	dir := t.TempDir()
	testFile := filepath.Join(dir, "test.txt")
	os.WriteFile(testFile, []byte("hello"), 0644)

	// Add watch
	hub.addWatch(dir, "test.txt")

	hub.mu.Lock()
	if hub.refCounts[dir] != 1 {
		t.Errorf("expected refcount 1, got %d", hub.refCounts[dir])
	}
	hub.mu.Unlock()

	// Add another watch for same path
	hub.addWatch(dir, "test.txt")

	hub.mu.Lock()
	if hub.refCounts[dir] != 2 {
		t.Errorf("expected refcount 2, got %d", hub.refCounts[dir])
	}
	hub.mu.Unlock()

	// Remove one watch
	hub.removeWatch(dir)

	hub.mu.Lock()
	if hub.refCounts[dir] != 1 {
		t.Errorf("expected refcount 1, got %d", hub.refCounts[dir])
	}
	hub.mu.Unlock()

	// Remove last watch
	hub.removeWatch(dir)

	hub.mu.Lock()
	if _, exists := hub.refCounts[dir]; exists {
		t.Error("expected path to be removed from refCounts")
	}
	hub.mu.Unlock()
}

func TestWatcherHub_FileModification(t *testing.T) {
	hub := newWatcherHub()
	defer hub.close()

	dir := t.TempDir()
	testFile := filepath.Join(dir, "test.txt")
	os.WriteFile(testFile, []byte("hello"), 0644)

	hub.addWatch(dir, "test.txt")

	// Modify the file
	os.WriteFile(testFile, []byte("world"), 0644)

	// Wait for debounce
	time.Sleep(200 * time.Millisecond)

	// Verify no panic occurred (basic smoke test)
}

func TestWatcherHub_UnregisterClient(t *testing.T) {
	hub := newWatcherHub()
	defer hub.close()

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "test.txt"), []byte("hello"), 0644)

	client := &wsClient{
		hub:     hub,
		watched: make(map[string]struct{}),
	}
	hub.registerClient(client)

	client.mu.Lock()
	client.watched[dir] = struct{}{}
	client.mu.Unlock()
	hub.addWatch(dir, "test.txt")

	// Unregister should cleanup
	hub.unregisterClient(client)

	hub.mu.Lock()
	if _, exists := hub.clients[client]; exists {
		t.Error("client should be removed")
	}
	if _, exists := hub.refCounts[dir]; exists {
		t.Error("watch should be cleaned up")
	}
	hub.mu.Unlock()
}

func TestHandleWebSocket_Origin(t *testing.T) {
	dir := t.TempDir()
	hub := newWatcherHub()
	t.Cleanup(func() { hub.close() })
	allowed := newHostAllowlist("devbox", "files.example.com")
	srv := httptest.NewServer(newHandler(dir, hub, newAuthState(false, ""), allowed, uploadConfig{}))
	t.Cleanup(srv.Close)

	serverHost := srv.Listener.Addr().String() // 127.0.0.1:<port>
	_, port, err := net.SplitHostPort(serverHost)
	if err != nil {
		t.Fatalf("split %q: %v", serverHost, err)
	}
	wsURL := "ws://" + serverHost + "/ws"

	tests := []struct {
		name   string
		host   string // Host header to send; "" uses the server address
		origin string // "" sends no Origin header
		want   int    // 0 means the connection is accepted
	}{
		{"no Origin", "", "", 0},
		{"same origin", "", "http://" + serverHost, 0},
		{"same origin over https", "", "https://" + serverHost, 0},
		{"allowed host name", "devbox:" + port, "http://devbox:" + port, 0},
		{"other site", "", "http://evil.example:" + port, http.StatusForbidden},
		{"other port", "", "http://127.0.0.1:1", http.StatusForbidden},
		{"localhost page to 127.0.0.1", "", "http://localhost:" + port, http.StatusForbidden},
		{"null Origin", "", "null", http.StatusForbidden},
		// DNS rebinding: Origin matches Host, but the Host check rejects it.
		{"DNS rebinding", "evil.example:" + port, "http://evil.example:" + port, http.StatusForbidden},
		// A reverse proxy that rewrites Host is not supported, even when
		// the outside name is passed to --allowed-host.
		{"proxy rewrote Host", "", "https://files.example.com", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			header := http.Header{}
			if tt.origin != "" {
				header.Set("Origin", tt.origin)
			}
			conn, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
				Host:       tt.host,
				HTTPHeader: header,
			})
			if tt.want == 0 {
				if err != nil {
					t.Fatalf("expected the connection to be accepted: %v", err)
				}
				conn.Close(websocket.StatusNormalClosure, "")
				return
			}
			if err == nil {
				conn.Close(websocket.StatusNormalClosure, "")
				t.Fatalf("expected the connection to be rejected with %d", tt.want)
			}
			if resp == nil {
				t.Fatalf("expected an HTTP response with %d: %v", tt.want, err)
			}
			if resp.StatusCode != tt.want {
				t.Errorf("expected %d, got %d", tt.want, resp.StatusCode)
			}
		})
	}
}
