package websocket

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestNextDelay(t *testing.T) {
	if got := nextDelay(1*time.Second, 30*time.Second); got != 2*time.Second {
		t.Fatalf("got %v", got)
	}
	if got := nextDelay(20*time.Second, 30*time.Second); got != 30*time.Second {
		t.Fatalf("got %v", got)
	}
	if got := nextDelay(20*time.Second, 0); got != 40*time.Second {
		t.Fatalf("got %v", got)
	}
}

func TestRunnerReconnectsAndConsumesMessages(t *testing.T) {
	var accepted int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accepted++
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Fatalf("accept: %v", err)
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		ctx := r.Context()
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"ok":true}`))
		// Close after first message to force reconnect.
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	client := New(wsURL)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	messages := make(chan []byte, 10)
	var connects, reconnects, errs int
	runner := &Runner{
		Client:  client,
		Backoff: BackoffConfig{Initial: 5 * time.Millisecond, Max: 5 * time.Millisecond},
		Logger:  logger,
		OnMessage: func(_ context.Context, b []byte) {
			messages <- append([]byte(nil), b...)
			// Stop after second delivery (i.e. after reconnect).
			if len(messages) >= 2 {
				cancel()
			}
		},
		OnConnect:   func() { connects++ },
		OnReconnect: func() { reconnects++ },
		OnError:     func(error) { errs++ },
	}

	done := make(chan struct{})
	go func() {
		runner.Run(ctx)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not stop")
	}

	if connects < 2 {
		t.Fatalf("expected at least 2 connects, got %d", connects)
	}
	if reconnects < 1 {
		t.Fatalf("expected reconnect callback, got %d", reconnects)
	}
	if errs == 0 {
		t.Fatalf("expected session error callback")
	}
	if got := len(messages); got < 2 {
		t.Fatalf("expected 2 messages, got %d", got)
	}
}

func TestRunnerStopsOnContextCancelDuringBackoff(t *testing.T) {
	client := New("ws://127.0.0.1:1") // dial will fail fast
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	r := &Runner{Client: client, Backoff: BackoffConfig{Initial: time.Second, Max: time.Second}, Logger: logger}
	start := time.Now()
	r.Run(ctx)
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("runner did not respect context cancellation")
	}
}

func TestRunnerOnErrorNilSafe(t *testing.T) {
	// Ensure callbacks are optional.
	r := &Runner{Client: New("ws://127.0.0.1:1"), Backoff: BackoffConfig{Initial: time.Millisecond, Max: time.Millisecond}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	r.Run(ctx)
	_ = errors.New
}
