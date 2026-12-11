// Package config loads the exporter's runtime configuration from YAML.
//
// The exporter can also run with no config file at all, in which case Default()
// values are used. Any field present in the file overrides the corresponding
// default.
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level configuration document.
type Config struct {
	WebSocket WebSocketConfig `yaml:"websocket"`
	HTTP      HTTPConfig      `yaml:"http"`
	Reconnect ReconnectConfig `yaml:"reconnect"`
	Auth      AuthConfig      `yaml:"auth"`
	Limits    LimitsConfig    `yaml:"limits"`
	// APIKey is a legacy top-level field kept for backward compatibility.
	// Prefer auth.api_key / auth.api_key_env / auth.api_key_file.
	APIKey string `yaml:"api_key,omitempty"`
}

// WebSocketConfig holds GoAccess dashboard connection settings.
type WebSocketConfig struct {
	URL string `yaml:"url"`
}

// HTTPConfig configures the Prometheus/health HTTP listener.
type HTTPConfig struct {
	Listen string `yaml:"listen"`
}

// AuthConfig configures authentication for the HTTP surface.
type AuthConfig struct {
	// APIKey is an inline secret (discouraged for production; prefer APIKeyEnv/APIKeyFile).
	APIKey string `yaml:"api_key,omitempty"`
	// APIKeyEnv names an environment variable containing the API key.
	APIKeyEnv string `yaml:"api_key_env,omitempty"`
	// APIKeyFile is a path to a file containing the API key.
	APIKeyFile string `yaml:"api_key_file,omitempty"`
	// AllowInsecureNoAuth permits binding non-loopback listeners without an API key.
	// Default false: startup validation fails for non-loopback binds without auth.
	AllowInsecureNoAuth bool `yaml:"allow_insecure_no_auth,omitempty"`
}

// ReconnectConfig tunes the exponential backoff between WebSocket sessions.
type ReconnectConfig struct {
	Initial time.Duration `yaml:"initial"`
	Max     time.Duration `yaml:"max"`
}

// LimitsConfig bounds exported metric cardinality/size from upstream payloads.
type LimitsConfig struct {
	MaxRowsPerPanel  int `yaml:"max_rows_per_panel"`
	MaxItemsPerGroup int `yaml:"max_items_per_group"`
	MaxLabelValueLen int `yaml:"max_label_value_len"`
	MaxTotalSeries   int `yaml:"max_total_series"`
}

// Default returns the configuration used when no config file is provided.
func Default() Config {
	return Config{
		WebSocket: WebSocketConfig{URL: "ws://localhost:7890"},
		// Secure default: loopback-only. For remote Prometheus scraping, bind to a
		// specific interface (e.g. 0.0.0.0:9105) and configure auth/TLS.
		HTTP:      HTTPConfig{Listen: "127.0.0.1:9105"},
		Reconnect: ReconnectConfig{Initial: time.Second, Max: 30 * time.Second},
		Limits: LimitsConfig{
			MaxRowsPerPanel:  100,
			MaxItemsPerGroup: 100,
			MaxLabelValueLen: 256,
			MaxTotalSeries:   5000,
		},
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
	if _, _, err := net.SplitHostPort(cfg.HTTP.Listen); err != nil {
		return fmt.Errorf("http.listen must be in host:port form: %w", err)
	}
	if cfg.Reconnect.Initial <= 0 {
		cfg.Reconnect.Initial = time.Second
	}
	if cfg.Reconnect.Max <= 0 {
		cfg.Reconnect.Max = 30 * time.Second
	}
	if cfg.Limits.MaxRowsPerPanel <= 0 {
		cfg.Limits.MaxRowsPerPanel = 100
	}
	if cfg.Limits.MaxItemsPerGroup <= 0 {
		cfg.Limits.MaxItemsPerGroup = 100
	}
	if cfg.Limits.MaxLabelValueLen <= 0 {
		cfg.Limits.MaxLabelValueLen = 256
	}
	if cfg.Limits.MaxTotalSeries <= 0 {
		cfg.Limits.MaxTotalSeries = 5000
	}
	if strings.TrimSpace(cfg.APIKey) != "" && strings.TrimSpace(cfg.Auth.APIKey) != "" && strings.TrimSpace(cfg.APIKey) != strings.TrimSpace(cfg.Auth.APIKey) {
		return fmt.Errorf("api_key and auth.api_key are both set with different values")
	}
	if _, err := cfg.ResolveAPIKey(); err != nil {
		return err
	}
	return nil
}

// ResolveAPIKey returns the effective metrics API key.
// Precedence: auth.api_key_file > auth.api_key_env > auth.api_key > legacy api_key.
func (c Config) ResolveAPIKey() (string, error) {
	if path := strings.TrimSpace(c.Auth.APIKeyFile); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read auth.api_key_file %q: %w", path, err)
		}
		key := strings.TrimSpace(string(b))
		if key == "" {
			return "", fmt.Errorf("auth.api_key_file %q is empty", path)
		}
		return key, nil
	}
	if name := strings.TrimSpace(c.Auth.APIKeyEnv); name != "" {
		key := strings.TrimSpace(os.Getenv(name))
		if key == "" {
			return "", fmt.Errorf("auth.api_key_env %q is not set or empty", name)
		}
		return key, nil
	}
	if key := strings.TrimSpace(c.Auth.APIKey); key != "" {
		return key, nil
	}
	if key := strings.TrimSpace(c.APIKey); key != "" {
		return key, nil
	}
	return "", nil
}

// ListenIsLoopback reports whether the configured HTTP listen address binds only
// to loopback. Empty host (e.g. ":9105") is treated as non-loopback.
func (c Config) ListenIsLoopback() (bool, error) {
	host, _, err := net.SplitHostPort(c.HTTP.Listen)
	if err != nil {
		// Allow plain port-less host forms poorly? no; ListenAndServe expects host:port.
		return false, fmt.Errorf("http.listen must be in host:port form: %w", err)
	}
	if host == "" {
		return false, nil
	}
	if strings.EqualFold(host, "localhost") {
		return true, nil
	}
	ip := net.ParseIP(host)
	if ip == nil {
		// Hostname: conservative (not provably loopback-only).
		return false, nil
	}
	return ip.IsLoopback(), nil
}

// ConfigFileWarnings returns non-fatal security warnings about the config file.
func ConfigFileWarnings(path string, hasAPIKey bool) []string {
	if path == "" || !hasAPIKey {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	mode := info.Mode().Perm()
	var warnings []string
	if mode&0o077 != 0 {
		warnings = append(warnings, fmt.Sprintf("config file %q is group/world-accessible (%#o); restrict to 0600/0640 when it contains secrets", path, mode))
	}
	return warnings
}

// SecretFileWarnings returns non-fatal security warnings about a secret-bearing file.
func SecretFileWarnings(path string) []string {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	mode := info.Mode().Perm()
	if mode&0o077 != 0 {
		return []string{fmt.Sprintf("secret file %q is group/world-accessible (%#o); restrict to 0600/0400", path, mode)}
	}
	return nil
}
