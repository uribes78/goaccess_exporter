// Package config loads the exporter's runtime configuration from YAML.
//
// The exporter can also run with no config file at all, in which case Default()
// values are used. Any field present in the file overrides the corresponding
// default.
package config

import (
	"fmt"
	"net/url"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level configuration document.
type Config struct {
	WebSocket WebSocketConfig `yaml:"websocket"`
	HTTP      HTTPConfig      `yaml:"http"`
	Reconnect ReconnectConfig `yaml:"reconnect"`
	APIKey    string          `yaml:"api_key,omitempty"`
}

// WebSocketConfig holds GoAccess dashboard connection settings.
type WebSocketConfig struct {
	URL string `yaml:"url"`
}

// HTTPConfig configures the Prometheus/health HTTP listener.
type HTTPConfig struct {
	Listen string `yaml:"listen"`
}

// ReconnectConfig tunes the exponential backoff between WebSocket sessions.
type ReconnectConfig struct {
	Initial time.Duration `yaml:"initial"`
	Max     time.Duration `yaml:"max"`
}

// Default returns the configuration used when no config file is provided.
func Default() Config {
	return Config{
		WebSocket: WebSocketConfig{URL: "ws://localhost:7890"},
		HTTP:      HTTPConfig{Listen: ":9105"},
		Reconnect: ReconnectConfig{Initial: time.Second, Max: 30 * time.Second},
	}
}

// Load reads path as YAML and overlays it on top of Default. An empty path
// short-circuits to Default without touching the filesystem.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config %q: %w", path, err)
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config %q: %w", path, err)
	}
	if err := validate(&cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func validate(cfg *Config) error {
	if cfg.WebSocket.URL == "" {
		return fmt.Errorf("websocket.url is required")
	}
	u, err := url.Parse(cfg.WebSocket.URL)
	if err != nil {
		return fmt.Errorf("websocket.url is invalid: %w", err)
	}
	switch u.Scheme {
	case "ws", "wss":
	default:
		return fmt.Errorf("websocket.url must use ws or wss scheme")
	}
	if u.Host == "" {
		return fmt.Errorf("websocket.url must include a host")
	}
	if cfg.HTTP.Listen == "" {
		return fmt.Errorf("http.listen is required")
	}
	if cfg.Reconnect.Initial <= 0 {
		cfg.Reconnect.Initial = time.Second
	}
	if cfg.Reconnect.Max <= 0 {
		cfg.Reconnect.Max = 30 * time.Second
	}
	return nil
}
