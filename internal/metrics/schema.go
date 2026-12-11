// Package metrics declares the Prometheus metric contract exposed by the exporter.
//
// This file is the single source of truth for metric names, labels and help
// text. The collector in a sibling file consumes Series values from here to
// build prometheus descriptors; no other code should hard-code metric names.
//
// Naming follows the goaccess_ prefix convention. Metrics whose values are
// snapshots derived from the current log window are named with the _total
// suffix when they represent cumulative counts, or with an explicit unit when
// they represent a measurement (e.g. _bytes, _seconds). Under the hood every
// series is exported as a gauge because GoAccess replaces (not increments) the
// value on each dashboard update.
package metrics

// Namespace applied to every metric name.
const Namespace = "goaccess"

// Series describes one Prometheus metric contract.
//
// A Series with an empty Labels slice is a scalar metric; otherwise it is a
// vector whose label set matches Labels in order.
type Series struct {
	Name   string
	Help   string
	Labels []string
}

// -----------------------------------------------------------------------------
// General block (payload.general) — scalar snapshots.
// -----------------------------------------------------------------------------

var (
	Requests = Series{
		Name: "goaccess_requests_total",
		Help: "Total requests processed by GoAccess in the current log window.",
	}
	ValidRequests = Series{
		Name: "goaccess_valid_requests_total",
		Help: "Valid requests processed by GoAccess in the current log window.",
	}
	FailedRequests = Series{
		Name: "goaccess_failed_requests_total",
		Help: "Failed (unparseable) requests reported by GoAccess.",
	}
	UniqueVisitors = Series{
		Name: "goaccess_unique_visitors_total",
		Help: "Distinct visitors observed by GoAccess.",
	}
	UniqueFiles = Series{
		Name: "goaccess_unique_files_total",
		Help: "Distinct files requested in the current log window.",
	}
	UniqueReferrers = Series{
		Name: "goaccess_unique_referrers_total",
		Help: "Distinct referrers observed in the current log window.",
	}
	UniqueNotFound = Series{
		Name: "goaccess_unique_not_found_total",
		Help: "Distinct URLs that produced 404 responses.",
	}
	UniqueStaticFiles = Series{
		Name: "goaccess_unique_static_files_total",
		Help: "Distinct static files served in the current log window.",
	}
	ExcludedHits = Series{
		Name: "goaccess_excluded_hits_total",
		Help: "Number of hits excluded by GoAccess filters.",
	}
	BandwidthBytes = Series{
		Name: "goaccess_bandwidth_bytes",
		Help: "Cumulative bandwidth served in the current log window (bytes).",
	}
	LogSizeBytes = Series{
		Name: "goaccess_log_size_bytes",
		Help: "Size of the source log file (bytes).",
	}
	GenerationSeconds = Series{
		Name: "goaccess_generation_seconds",
		Help: "Time GoAccess spent generating the last report (seconds).",
	}
	Info = Series{
		Name:   "goaccess_info",
		Help:   "Informational metric describing the current log window. Always 1.",
		Labels: []string{"log_path", "start_date", "end_date", "date_time"},
	}
)

// -----------------------------------------------------------------------------
// Visitors panel — per-day rollup keyed by YYYYMMDD.
// -----------------------------------------------------------------------------

var (
	VisitorsHits = Series{
		Name:   "goaccess_visitors_hits",
		Help:   "Hits per day.",
		Labels: []string{"date"},
	}
	VisitorsUnique = Series{
		Name:   "goaccess_visitors_unique",
		Help:   "Unique visitors per day.",
		Labels: []string{"date"},
	}
	VisitorsBytes = Series{
		Name:   "goaccess_visitors_bytes",
		Help:   "Bytes served per day.",
		Labels: []string{"date"},
	}
)

// -----------------------------------------------------------------------------
// Endpoint metrics — cover requests, static_requests and not_found panels.
// The `kind` label discriminates the origin panel so downstream queries can
// filter or aggregate across all three.
// -----------------------------------------------------------------------------

// EndpointKind label values.
const (
	EndpointKindDynamic  = "dynamic"
	EndpointKindStatic   = "static"
	EndpointKindNotFound = "not_found"
)

var (
	EndpointHits = Series{
		Name:   "goaccess_endpoint_hits",
		Help:   "Hits per endpoint.",
		Labels: []string{"kind", "endpoint", "method", "protocol"},
	}
	EndpointVisitors = Series{
		Name:   "goaccess_endpoint_visitors",
		Help:   "Unique visitors per endpoint.",
		Labels: []string{"kind", "endpoint", "method", "protocol"},
	}
	EndpointBytes = Series{
		Name:   "goaccess_endpoint_bytes",
		Help:   "Bytes served per endpoint.",
		Labels: []string{"kind", "endpoint", "method", "protocol"},
	}
)

// -----------------------------------------------------------------------------
// Hosts panel — one row per remote host address.
// -----------------------------------------------------------------------------

var (
	HostHits = Series{
		Name:   "goaccess_host_hits",
		Help:   "Hits per remote host.",
		Labels: []string{"host"},
	}
	HostVisitors = Series{
		Name:   "goaccess_host_visitors",
		Help:   "Unique visitors per remote host.",
		Labels: []string{"host"},
	}
	HostBytes = Series{
		Name:   "goaccess_host_bytes",
		Help:   "Bytes served per remote host.",
		Labels: []string{"host"},
	}
)

// -----------------------------------------------------------------------------
// OS panel — `group` is the family (e.g. "Android"), `os` the specific version.
// Rows without children are emitted with group == os.
// -----------------------------------------------------------------------------

var (
	OSHits = Series{
		Name:   "goaccess_os_hits",
		Help:   "Hits per operating system.",
		Labels: []string{"group", "os"},
	}
	OSVisitors = Series{
		Name:   "goaccess_os_visitors",
		Help:   "Unique visitors per operating system.",
		Labels: []string{"group", "os"},
	}
	OSBytes = Series{
		Name:   "goaccess_os_bytes",
		Help:   "Bytes served per operating system.",
		Labels: []string{"group", "os"},
	}
)

// -----------------------------------------------------------------------------
// Browsers panel — `group` is the browser family, `browser` the specific entry.
// -----------------------------------------------------------------------------

var (
	BrowserHits = Series{
		Name:   "goaccess_browser_hits",
		Help:   "Hits per browser.",
		Labels: []string{"group", "browser"},
	}
	BrowserVisitors = Series{
		Name:   "goaccess_browser_visitors",
		Help:   "Unique visitors per browser.",
		Labels: []string{"group", "browser"},
	}
	BrowserBytes = Series{
		Name:   "goaccess_browser_bytes",
		Help:   "Bytes served per browser.",
		Labels: []string{"group", "browser"},
	}
)

// -----------------------------------------------------------------------------
// Visit time panel — hourly distribution, `hour` label is "00".."23".
// -----------------------------------------------------------------------------

var (
	HourHits = Series{
		Name:   "goaccess_hour_hits",
		Help:   "Hits per hour of day (00-23).",
		Labels: []string{"hour"},
	}
	HourVisitors = Series{
		Name:   "goaccess_hour_visitors",
		Help:   "Unique visitors per hour of day.",
		Labels: []string{"hour"},
	}
	HourBytes = Series{
		Name:   "goaccess_hour_bytes",
		Help:   "Bytes served per hour of day.",
		Labels: []string{"hour"},
	}
)

// -----------------------------------------------------------------------------
// Referring sites panel.
// -----------------------------------------------------------------------------

var (
	ReferrerHits = Series{
		Name:   "goaccess_referrer_hits",
		Help:   "Hits per referring site.",
		Labels: []string{"referrer"},
	}
	ReferrerVisitors = Series{
		Name:   "goaccess_referrer_visitors",
		Help:   "Unique visitors per referring site.",
		Labels: []string{"referrer"},
	}
	ReferrerBytes = Series{
		Name:   "goaccess_referrer_bytes",
		Help:   "Bytes served per referring site.",
		Labels: []string{"referrer"},
	}
)

// -----------------------------------------------------------------------------
// Status codes panel — `group` is the status class ("2xx Success", ...) and
// `code` is the full status description (e.g. "200 - OK: ...").
// -----------------------------------------------------------------------------

var (
	StatusHits = Series{
		Name:   "goaccess_status_hits",
		Help:   "Hits per HTTP status code.",
		Labels: []string{"group", "code"},
	}
	StatusVisitors = Series{
		Name:   "goaccess_status_visitors",
		Help:   "Unique visitors per HTTP status code.",
		Labels: []string{"group", "code"},
	}
	StatusBytes = Series{
		Name:   "goaccess_status_bytes",
		Help:   "Bytes served per HTTP status code.",
		Labels: []string{"group", "code"},
	}
)

// All lists every declared Series in a stable order. The collector iterates it
// to register descriptors, and tests iterate it to enforce naming invariants.
var All = []Series{
	Requests, ValidRequests, FailedRequests,
	UniqueVisitors, UniqueFiles, UniqueReferrers, UniqueNotFound, UniqueStaticFiles,
	ExcludedHits, BandwidthBytes, LogSizeBytes, GenerationSeconds, Info,

	VisitorsHits, VisitorsUnique, VisitorsBytes,
	EndpointHits, EndpointVisitors, EndpointBytes,
	HostHits, HostVisitors, HostBytes,
	OSHits, OSVisitors, OSBytes,
	BrowserHits, BrowserVisitors, BrowserBytes,
	HourHits, HourVisitors, HourBytes,
	ReferrerHits, ReferrerVisitors, ReferrerBytes,
	StatusHits, StatusVisitors, StatusBytes,
}
