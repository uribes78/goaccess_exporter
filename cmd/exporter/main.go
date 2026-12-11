// Command exporter is the GoAccess → Prometheus bridge.
//
// It maintains a permanent WebSocket connection to a GoAccess dashboard,
// caches the latest snapshot in memory, and exposes it over HTTP as
// Prometheus metrics plus /health and /ready endpoints.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/cache"
	"gitlab-clz/calzzapato/goaccess-exporter/internal/config"
	exphttp "gitlab-clz/calzzapato/goaccess-exporter/internal/http"
	"gitlab-clz/calzzapato/goaccess-exporter/internal/metrics"
	"gitlab-clz/calzzapato/goaccess-exporter/internal/parser"
	ws "gitlab-clz/calzzapato/goaccess-exporter/internal/websocket"
)

func main() {
	cfgPath := flag.String("config", "", "path to YAML config file (optional; defaults used if empty)")
	debug := flag.Bool("debug", false, "enable debug logging")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		logger.Error("load config", "err", err)
		os.Exit(1)
	}
	apiKey, err := cfg.ResolveAPIKey()
	if err != nil {
		logger.Error("resolve api key", "err", err)
		os.Exit(1)
	}
	for _, w := range config.ConfigFileWarnings(*cfgPath, apiKey != "") {
		logger.Warn("config security warning", "warning", w)
	}
	for _, w := range config.SecretFileWarnings(cfg.Auth.APIKeyFile) {
		logger.Warn("config security warning", "warning", w)
	}
	loopback, err := cfg.ListenIsLoopback()
	if err != nil {
		logger.Error("validate listen address", "err", err)
		os.Exit(1)
	}
	if !loopback && apiKey == "" && !cfg.Auth.AllowInsecureNoAuth {
		logger.Error("refusing to bind non-loopback listen address without API key; set auth.api_key/_env/_file or auth.allow_insecure_no_auth=true for trusted private networks")
		os.Exit(1)
	}
	if !loopback && apiKey == "" && cfg.Auth.AllowInsecureNoAuth {
		logger.Warn("binding non-loopback listen address without API key (allow_insecure_no_auth=true); /metrics and operational endpoints are exposed")
	}
	if cfg.APIKey != "" {
		logger.Warn("config field api_key is deprecated; use auth.api_key, auth.api_key_env, or auth.api_key_file")
	}
	if strings.TrimSpace(cfg.Auth.APIKey) != "" {
		logger.Warn("config field auth.api_key stores a secret inline; prefer auth.api_key_env or auth.api_key_file")
	}
	logger.Info("starting goaccess-exporter",
		"websocket", cfg.WebSocket.URL,
		"listen", cfg.HTTP.Listen,
		"listen_loopback", loopback,
		"api_key_set", apiKey != "",
	)

	state := cache.New()

	collector := metrics.NewCollectorWithLimits(state, metrics.Limits{
		MaxRowsPerPanel:  cfg.Limits.MaxRowsPerPanel,
		MaxItemsPerGroup: cfg.Limits.MaxItemsPerGroup,
		MaxLabelValueLen: cfg.Limits.MaxLabelValueLen,
		MaxTotalSeries:   cfg.Limits.MaxTotalSeries,
	})
	exporterMetrics := metrics.NewExporterMetrics()
	collector.SetExporterMetrics(exporterMetrics)

	registry := prometheus.NewRegistry()
	registry.MustRegister(collectors.NewGoCollector())
	registry.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	registry.MustRegister(collector)
	exporterMetrics.Register(registry)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	runner := &ws.Runner{
		Client:  ws.New(cfg.WebSocket.URL),
		Backoff: ws.BackoffConfig{Initial: cfg.Reconnect.Initial, Max: cfg.Reconnect.Max},
		Logger:  logger,
		OnMessage: func(_ context.Context, raw []byte) {
			var payload parser.Payload
			if err := json.Unmarshal(raw, &payload); err != nil {
				exporterMetrics.PayloadDecodeErrorsTotal.Inc()
				logger.Error("decode payload", "err", err, "bytes", len(raw))
				return
			}
			state.Set(payload)
			exporterMetrics.LastPayloadBytes.Set(float64(len(raw)))
			exporterMetrics.LastPayloadTimestamp.Set(float64(time.Now().Unix()))
			logger.Debug("payload ingested",
				"bytes", len(raw),
				"requests", payload.General.TotalRequests,
				"visitors", payload.General.UniqueVisitors,
			)
		},
		OnState:     func(connected bool) { state.SetConnected(connected) },
		OnConnect:   func() { exporterMetrics.WSConnectsTotal.Inc() },
		OnError:     func(error) { exporterMetrics.WSErrorsTotal.Inc() },
		OnReconnect: func() { exporterMetrics.WSReconnectsTotal.Inc() },
	}

	server := exphttp.NewServer(cfg.HTTP.Listen, state, registry, logger, apiKey)
	server.SetExporterMetrics(exporterMetrics)

	done := make(chan struct{})
	go func() {
		runner.Run(ctx)
		close(done)
	}()

	if err := server.Run(ctx); err != nil {
		logger.Error("http server", "err", err)
		cancel()
		<-done
		os.Exit(1)
	}
	<-done
	logger.Info("shutdown complete")
}
