package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/config"
)

func TestDefault(t *testing.T) {
	c := config.Default()
	if c.WebSocket.URL == "" {
		t.Error("default websocket url is empty")
	}
	if c.HTTP.Listen == "" {
		t.Error("default http listen is empty")
	}
	if c.Reconnect.Initial <= 0 || c.Reconnect.Max <= 0 {
		t.Errorf("default reconnect durations must be positive, got %+v", c.Reconnect)
	}
}

func TestLoadEmptyPathReturnsDefault(t *testing.T) {
	got, err := config.Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := config.Default()
	if got != want {
		t.Errorf("empty path did not return Default(): got %+v want %+v", got, want)
	}
}

func TestLoadFileOverrides(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cfg.yaml")
	body := `
websocket:
  url: ws://example.internal:1234
http:
  listen: :9999
reconnect:
  initial: 500ms
  max: 15s
`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := config.Load(p)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.WebSocket.URL != "ws://example.internal:1234" {
		t.Errorf("websocket.url: got %q", c.WebSocket.URL)
	}
	if c.HTTP.Listen != ":9999" {
		t.Errorf("http.listen: got %q", c.HTTP.Listen)
	}
	if c.Reconnect.Initial != 500*time.Millisecond {
		t.Errorf("reconnect.initial: got %v", c.Reconnect.Initial)
	}
	if c.Reconnect.Max != 15*time.Second {
		t.Errorf("reconnect.max: got %v", c.Reconnect.Max)
	}
}

func TestLoadRejectsEmptyRequired(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cfg.yaml")
	body := "websocket:\n  url: \"\"\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(p); err == nil {
		t.Error("expected error for empty websocket.url, got nil")
	}
}

func TestLoadRejectsInvalidWebSocketURL(t *testing.T) {
	cases := []string{
		"websocket:\n  url: \"http://localhost:7890\"\n",
		"websocket:\n  url: \"ftp://localhost:7890\"\n",
		"websocket:\n  url: \"ws://\"\n",
	}
	for _, body := range cases {
		dir := t.TempDir()
		p := filepath.Join(dir, "cfg.yaml")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := config.Load(p); err == nil {
			t.Errorf("expected error for invalid websocket config: %q", body)
		}
	}
}

func TestLoadAcceptsSecureWebSocketURL(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cfg.yaml")
	body := "websocket:\n  url: \"wss://example.internal:7890/ws\"\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(p)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.WebSocket.URL != "wss://example.internal:7890/ws" {
		t.Fatalf("unexpected url: %s", cfg.WebSocket.URL)
	}
}
