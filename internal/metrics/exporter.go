package metrics

import "github.com/prometheus/client_golang/prometheus"

// ExporterMetrics exposes operational/self-metrics for the exporter process.
type ExporterMetrics struct {
	WSConnectsTotal           prometheus.Counter
	WSReconnectsTotal         prometheus.Counter
	WSErrorsTotal             prometheus.Counter
	PayloadDecodeErrorsTotal  prometheus.Counter
	UnauthorizedRequestsTotal prometheus.Counter
	LastPayloadBytes          prometheus.Gauge
	LastPayloadTimestamp      prometheus.Gauge
	LastEmittedSeries         prometheus.Gauge
	LastDroppedRows           prometheus.Gauge
	LastDroppedSeries         prometheus.Gauge
}

func NewExporterMetrics() *ExporterMetrics {
	return &ExporterMetrics{
		WSConnectsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "goaccess_exporter_ws_connects_total",
			Help: "Total successful WebSocket connections to GoAccess.",
		}),
		WSReconnectsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "goaccess_exporter_ws_reconnects_total",
			Help: "Total WebSocket reconnect attempts scheduled after a session ended.",
		}),
		WSErrorsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "goaccess_exporter_ws_errors_total",
			Help: "Total WebSocket session/dial errors.",
		}),
		PayloadDecodeErrorsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "goaccess_exporter_payload_decode_errors_total",
			Help: "Total GoAccess payload decode errors.",
		}),
		UnauthorizedRequestsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "goaccess_exporter_unauthorized_requests_total",
			Help: "Total unauthorized requests to protected HTTP endpoints.",
		}),
		LastPayloadBytes: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "goaccess_exporter_last_payload_bytes",
			Help: "Size in bytes of the last successfully decoded GoAccess payload.",
		}),
		LastPayloadTimestamp: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "goaccess_exporter_last_payload_timestamp_seconds",
			Help: "Unix timestamp of the last successfully decoded GoAccess payload.",
		}),
		LastEmittedSeries: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "goaccess_exporter_last_emitted_series",
			Help: "Number of GoAccess metric series emitted during the last scrape.",
		}),
		LastDroppedRows: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "goaccess_exporter_last_dropped_rows",
			Help: "Number of GoAccess rows dropped by defensive limits during the last scrape.",
		}),
		LastDroppedSeries: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "goaccess_exporter_last_dropped_series_total",
			Help: "Number of series not emitted due to max_total_series cap during the last scrape.",
		}),
	}
}

func (m *ExporterMetrics) Register(reg prometheus.Registerer) {
	reg.MustRegister(
		m.WSConnectsTotal,
		m.WSReconnectsTotal,
		m.WSErrorsTotal,
		m.PayloadDecodeErrorsTotal,
		m.UnauthorizedRequestsTotal,
		m.LastPayloadBytes,
		m.LastPayloadTimestamp,
		m.LastEmittedSeries,
		m.LastDroppedRows,
		m.LastDroppedSeries,
	)
}
