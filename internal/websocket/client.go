// Package websocket implements a minimal client for the GoAccess dashboard
// WebSocket. It handles the connection lifecycle and returns raw JSON frames
// that the parser package can decode.
package websocket

import (
	"context"
	"fmt"

	"github.com/coder/websocket"
)

// DefaultReadLimit is the maximum size (in bytes) of a single WebSocket frame.
// GoAccess dashboards can grow to hundreds of KiB depending on log volume;
// 16 MiB gives comfortable headroom without allowing unbounded memory growth.
const DefaultReadLimit = 16 << 20

// Client is a thin wrapper over github.com/coder/websocket configured for GoAccess.
type Client struct {
	URL       string
	ReadLimit int64
}

// New returns a client that will connect to url with default limits.
func New(url string) *Client {
	return &Client{URL: url, ReadLimit: DefaultReadLimit}
}

// Conn is an open GoAccess WebSocket connection.
type Conn struct {
	inner *websocket.Conn
}

// Dial opens a new connection to c.URL. The returned Conn must be closed with
// Close when no longer needed.
func (c *Client) Dial(ctx context.Context) (*Conn, error) {
	inner, _, err := websocket.Dial(ctx, c.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", c.URL, err)
	}
	limit := c.ReadLimit
	if limit <= 0 {
		limit = DefaultReadLimit
	}
	inner.SetReadLimit(limit)
	return &Conn{inner: inner}, nil
}

// Read returns the next JSON payload emitted by GoAccess.
func (c *Conn) Read(ctx context.Context) ([]byte, error) {
	_, data, err := c.inner.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("read frame: %w", err)
	}
	return data, nil
}

// Close cleanly terminates the connection.
func (c *Conn) Close() error {
	return c.inner.Close(websocket.StatusNormalClosure, "")
}
