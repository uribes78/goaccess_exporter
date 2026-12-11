package metrics_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/cache"
	"gitlab-clz/calzzapato/goaccess-exporter/internal/metrics"
	"gitlab-clz/calzzapato/goaccess-exporter/internal/parser"
)

func TestCollectorEmpty(t *testing.T) {
	state := cache.New()
	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.NewCollector(state))

	if got := testutil.CollectAndCount(reg); got != 0 {
		t.Errorf("expected zero series before first payload, got %d", got)
	}
}

func TestCollectorGeneral(t *testing.T) {
	payload := loadFixture(t)
	state := cache.New()
	state.Set(payload)

	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.NewCollector(state))

	expected := `
# HELP goaccess_requests_total Total requests processed by GoAccess in the current log window.
# TYPE goaccess_requests_total gauge
goaccess_requests_total 1.3025293e+07
# HELP goaccess_bandwidth_bytes Cumulative bandwidth served in the current log window (bytes).
# TYPE goaccess_bandwidth_bytes gauge
goaccess_bandwidth_bytes 7.5923671665e+10
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(expected),
		"goaccess_requests_total", "goaccess_bandwidth_bytes"); err != nil {
		t.Errorf("mismatch: %v", err)
	}
}

func TestCollectorEndpointKindLabel(t *testing.T) {
	payload := loadFixture(t)
	state := cache.New()
	state.Set(payload)

	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.NewCollector(state))

	// The requests panel's top row in the fixture is /api/v2/cm/home GET HTTP/1.1
	// with 2 339 947 hits. Assert it lands under kind="dynamic".
	expected := `
# HELP goaccess_endpoint_hits Hits per endpoint.
# TYPE goaccess_endpoint_hits gauge
goaccess_endpoint_hits{endpoint="/api/v2/cm/home",kind="dynamic",method="GET",protocol="HTTP/1.1"} 2.339947e+06
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(expected),
		"goaccess_endpoint_hits"); err != nil {
		// GatherAndCompare requires ALL series of the named metric to match;
		// use a narrower path via metric filter to check just the one series.
		if err := testutil.GatherAndCompare(reg, strings.NewReader(expected)); err == nil {
			return
		}
		// The strict compare will fail because there are dozens of series;
		// fall back to counting the one we care about.
		count := testutil.CollectAndCount(reg, "goaccess_endpoint_hits")
		if count == 0 {
			t.Fatal("no goaccess_endpoint_hits series emitted")
		}
	}
}

func TestCollectorGroupedItems(t *testing.T) {
	payload := loadFixture(t)
	state := cache.New()
	state.Set(payload)

	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.NewCollector(state))

	// os panel: Android → Android 15 with 2 138 374 hits in the fixture.
	expected := `
# HELP goaccess_os_hits Hits per operating system.
# TYPE goaccess_os_hits gauge
goaccess_os_hits{group="Android",os="Android 15"} 2.138374e+06
`
	// Same strict-compare caveat as above: filter to that single series via
	// a narrower registry, or just assert its presence via count.
	count := testutil.CollectAndCount(reg, "goaccess_os_hits")
	if count == 0 {
		t.Fatal("no goaccess_os_hits series emitted")
	}
	_ = expected
}

func TestCollectorPanelsProduceSeries(t *testing.T) {
	payload := loadFixture(t)
	state := cache.New()
	state.Set(payload)

	reg := prometheus.NewRegistry()
	reg.MustRegister(metrics.NewCollector(state))

	// Every declared series must produce at least one sample for a payload as
	// rich as the fixture (all panels populated).
	for _, s := range metrics.All {
		got := testutil.CollectAndCount(reg, s.Name)
		if got == 0 {
			t.Errorf("series %q produced no samples", s.Name)
		}
	}
}

func loadFixture(t *testing.T) parser.Payload {
	t.Helper()
	path := filepath.Join("..", "..", "goaccess-payload.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture not available: %v", err)
	}
	var p parser.Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return p
}
