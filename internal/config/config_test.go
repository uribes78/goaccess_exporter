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
	if c.HTTP.Listen != "127.0.0.1:9105" {
		t.Errorf("default http listen: got %q want %q", c.HTTP.Listen, "127.0.0.1:9105")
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

func TestResolveAPIKeyPrecedence(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "key.txt")
	if err := os.WriteFile(keyFile, []byte("file-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EXPORTER_API_KEY", "env-secret")

	cfg := config.Default()
	cfg.APIKey = "legacy-secret"
	cfg.Auth.APIKey = "auth-secret"
	cfg.Auth.APIKeyEnv = "EXPORTER_API_KEY"
	cfg.Auth.APIKeyFile = keyFile

	got, err := cfg.ResolveAPIKey()
	if err != nil {
		t.Fatalf("ResolveAPIKey: %v", err)
	}
	if got != "file-secret" {
		t.Fatalf("got %q want %q", got, "file-secret")
	}

	cfg.Auth.APIKeyFile = ""
	got, err = cfg.ResolveAPIKey()
	if err != nil {
		t.Fatalf("ResolveAPIKey: %v", err)
	}
	if got != "env-secret" {
		t.Fatalf("got %q want %q", got, "env-secret")
	}

	cfg.Auth.APIKeyEnv = ""
	got, err = cfg.ResolveAPIKey()
	if err != nil {
		t.Fatalf("ResolveAPIKey: %v", err)
	}
	if got != "auth-secret" {
		t.Fatalf("got %q want %q", got, "auth-secret")
	}

	cfg.Auth.APIKey = ""
	got, err = cfg.ResolveAPIKey()
	if err != nil {
		t.Fatalf("ResolveAPIKey: %v", err)
	}
	if got != "legacy-secret" {
		t.Fatalf("got %q want %q", got, "legacy-secret")
	}
}

func TestLoadRejectsConflictingAPIKeys(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cfg.yaml")
	body := "api_key: \"a\"\nauth:\n  api_key: \"b\"\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(p); err == nil {
		t.Fatal("expected conflict error")
	}
}

func TestLoadRejectsMissingAPIKeyEnv(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cfg.yaml")
	body := "auth:\n  api_key_env: \"DEFINITELY_NOT_SET_EXPORTER_KEY\"\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(p); err == nil {
		t.Fatal("expected error for missing env key")
	}
}

func TestListenIsLoopback(t *testing.T) {
	cases := []struct {
		listen string
		want   bool
	}{
		{"127.0.0.1:9105", true},
		{"localhost:9105", true},
		{"[::1]:9105", true},
		{":9105", false},
		{"0.0.0.0:9105", false},
		{"192.168.1.10:9105", false},
	}
	for _, tc := range cases {
		cfg := config.Default()
		cfg.HTTP.Listen = tc.listen
		got, err := cfg.ListenIsLoopback()
		if err != nil {
			t.Fatalf("ListenIsLoopback(%q): %v", tc.listen, err)
		}
		if got != tc.want {
			t.Fatalf("ListenIsLoopback(%q): got %v want %v", tc.listen, got, tc.want)
		}
	}
}

func TestConfigFileWarnings(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "cfg.yaml")
	if err := os.WriteFile(p, []byte("websocket:\n  url: ws://localhost:7890\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	warnings := config.ConfigFileWarnings(p, true)
	if len(warnings) == 0 {
		t.Fatal("expected permission warning")
	}
	if got := config.ConfigFileWarnings(p, false); len(got) != 0 {
		t.Fatalf("expected no warnings when no api key, got %v", got)
	}
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := config.ConfigFileWarnings(p, true); len(got) != 0 {
		t.Fatalf("expected no warnings for 0600, got %v", got)
	}
}

func TestSecretFileWarnings(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "key")
	if err := os.WriteFile(p, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := config.SecretFileWarnings(p); len(got) == 0 {
		t.Fatal("expected warning for permissive secret file")
	}
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := config.SecretFileWarnings(p); len(got) != 0 {
		t.Fatalf("expected no warning, got %v", got)
	}
}
