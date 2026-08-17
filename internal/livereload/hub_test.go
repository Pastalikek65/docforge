package livereload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func wsURL(t *testing.T, h *Hub) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	go h.Run(ctx)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := h.Upgrade(w, r); err != nil {
			_ = err
		}
	}))
	wsurl := "ws" + strings.TrimPrefix(srv.URL, "http")
	return wsurl, func() {
		srv.Close()
		cancel()
	}
}

func dial(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	d := websocket.Dialer{}
	conn, _, err := d.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func readMessage(t *testing.T, conn *websocket.Conn, timeout time.Duration) (string, error) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	_, msg, err := conn.ReadMessage()
	return string(msg), err
}

func waitClients(t *testing.T, h *Hub, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if h.ClientCount() == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("client count = %d, want %d", h.ClientCount(), want)
}

func TestHubBroadcastsReloadToAllClients(t *testing.T) {
	h := NewHub()
	url, stop := wsURL(t, h)
	defer stop()

	c1 := dial(t, url)
	defer func() { _ = c1.Close() }()
	c2 := dial(t, url)
	defer func() { _ = c2.Close() }()
	waitClients(t, h, 2, 5*time.Second)

	h.Reload()

	for i, conn := range []*websocket.Conn{c1, c2} {
		msg, err := readMessage(t, conn, 5*time.Second)
		if err != nil {
			t.Fatalf("conn %d read error: %v", i, err)
		}
		if !strings.Contains(msg, "reload") {
			t.Fatalf("conn %d message = %q, want reload", i, msg)
		}
	}
}

func TestHubSurvivesClientDrop(t *testing.T) {
	h := NewHub()
	url, stop := wsURL(t, h)
	defer stop()

	c1 := dial(t, url)
	c2 := dial(t, url)
	waitClients(t, h, 2, 5*time.Second)

	_ = c1.Close()
	waitClients(t, h, 1, 5*time.Second)

	h.Reload()
	msg, err := readMessage(t, c2, 5*time.Second)
	if err != nil {
		t.Fatalf("remaining conn read error: %v", err)
	}
	if !strings.Contains(msg, "reload") {
		t.Fatalf("message = %q, want reload", msg)
	}
	if h.ClientCount() != 1 {
		t.Fatalf("client count = %d, want 1", h.ClientCount())
	}
	_ = c2.Close()
}

func TestReloadWithNoClientsDoesNotBlock(t *testing.T) {
	h := NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.Run(ctx)

	done := make(chan struct{})
	go func() {
		h.Reload()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Reload blocked with zero clients")
	}
	if h.ClientCount() != 0 {
		t.Fatalf("client count = %d, want 0", h.ClientCount())
	}
}

func TestSlowClientDroppedNotBlocking(t *testing.T) {
	h := NewHub()
	url, stop := wsURL(t, h)
	defer stop()

	slow := dial(t, url)
	defer func() { _ = slow.Close() }()
	fast := dial(t, url)
	defer func() { _ = fast.Close() }()
	waitClients(t, h, 2, 5*time.Second)

	// slow client reads nothing; flood beyond the per-client buffer.
	// Semantics: the fast client may miss some messages, but Reload must
	// never block and fast must still receive at least one.
	done := make(chan struct{})
	go func() {
		for i := 0; i < 20; i++ {
			h.Reload()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Reload blocked while a slow client stalled")
	}

	var fastHits atomic.Int64
	_ = fast.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, msg, err := fast.ReadMessage()
		if err != nil {
			break
		}
		if strings.Contains(string(msg), "reload") {
			fastHits.Add(1)
		}
	}
	if fastHits.Load() < 1 {
		t.Fatal("fast client received no messages")
	}
}
