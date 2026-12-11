// Package http wires the exporter's HTTP surface: /metrics for Prometheus,
// /health for observability, and /ready for orchestrators.
package http

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/cache"
	"gitlab-clz/calzzapato/goaccess-exporter/internal/metrics"
)

// Server bundles the exporter's HTTP endpoints against a shared cache.State.
type Server struct {
	listen    string
	state     *cache.State
	startedAt time.Time
	registry  *prometheus.Registry
	logger    *slog.Logger
	apiKey    string
	metrics   *metrics.ExporterMetrics
}

// NewServer wires the endpoints against a registry and a shared state.
func NewServer(listen string, state *cache.State, registry *prometheus.Registry, logger *slog.Logger, apiKey string) *Server {
	return &Server{
		listen:    listen,
		state:     state,
		startedAt: time.Now(),
		registry:  registry,
		logger:    logger,
		apiKey:    apiKey,
	}
}

// SetExporterMetrics attaches optional exporter self-metrics.
func (s *Server) SetExporterMetrics(m *metrics.ExporterMetrics) {
	s.metrics = m
}

// Handler returns the exporter's mux; useful for tests without spinning up a
// listener.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Create a metrics handler with optional API key protection
	metricsHandler := promhttp.HandlerFor(s.registry, promhttp.HandlerOpts{})

	// Apply API key protection to /metrics endpoint if apiKey is set
	if s.apiKey != "" {
		metricsHandler = s.withAPIKey(s.apiKey)(metricsHandler)
	}

	mux.Handle("/metrics", metricsHandler)
	mux.HandleFunc("/health", s.health)
	mux.HandleFunc("/ready", s.ready)
	return mux
}

// withAPIKey creates middleware to validate API key for /metrics endpoint.
func (s *Server) withAPIKey(authKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/metrics" && authKey != "" {
				provided, fromQuery := apiKeyFromRequest(r)
				if fromQuery {
					s.logger.Warn("deprecated api_key query parameter used; prefer X-API-Key or Authorization: Bearer", "path", r.URL.Path, "remote_addr", r.RemoteAddr)
				}
				if !apiKeyMatches(provided, authKey) {
					if s.metrics != nil {
						s.metrics.UnauthorizedRequestsTotal.Inc()
					}
					s.logger.Warn("unauthorized access attempt", "path", r.URL.Path, "remote_addr", r.RemoteAddr)
					w.Header().Set("WWW-Authenticate", "Bearer")
					http.Error(w, "Unauthorized", http.StatusUnauthorized)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func apiKeyFromRequest(r *http.Request) (value string, fromQuery bool) {
	if v := strings.TrimSpace(r.Header.Get("X-API-Key")); v != "" {
		return v, false
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if v := strings.TrimSpace(auth[7:]); v != "" {
			return v, false
		}
	}
	// Backward compatibility: query param is supported but discouraged because
	// URLs may leak via logs, proxies, and copied links.
	if v := r.URL.Query().Get("api_key"); v != "" {
		return v, true
	}
	return "", false
}

func apiKeyMatches(provided, expected string) bool {
	if provided == "" || expected == "" {
		return false
	}
	providedBytes := []byte(provided)
	expectedBytes := []byte(expected)
	if len(providedBytes) != len(expectedBytes) {
		return false
	}
	return subtle.ConstantTimeCompare(providedBytes, expectedBytes) == 1
}

// Run starts the HTTP server and blocks until ctx is cancelled or the
// underlying listener returns an error. On cancellation it attempts a
// graceful shutdown with a 5-second grace period.
func (s *Server) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              s.listen,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	s.logger.Info("http listener started", "addr", s.listen)

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutCtx)
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

type healthResponse struct {
	Connected   bool   `json:"connected"`
	Ready       bool   `json:"ready"`
	LastMessage string `json:"last_message,omitempty"`
	Uptime      string `json:"uptime"`
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	body := healthResponse{
		Connected: s.state.Connected(),
		Ready:     s.state.Ready(),
		Uptime:    time.Since(s.startedAt).Truncate(time.Second).String(),
	}
	if t := s.state.LastUpdate(); !t.IsZero() {
		body.LastMessage = t.UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) ready(w http.ResponseWriter, _ *http.Request) {
	if !s.state.Ready() {
		http.Error(w, "no payload received yet", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
