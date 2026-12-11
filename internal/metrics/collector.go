package metrics

import (
	"github.com/prometheus/client_golang/prometheus"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/cache"
	"gitlab-clz/calzzapato/goaccess-exporter/internal/parser"
)

// Collector implements prometheus.Collector on top of a cache.State snapshot.
//
// It emits every series declared in schema.go as a Gauge. GoAccess replaces
// (rather than increments) values on every dashboard update, which maps to
// gauge semantics even for series that carry a _total suffix — the suffix
// reflects "cumulative in the current log window", not counter monotonicity.
type Collector struct {
	state *cache.State
	descs map[string]*prometheus.Desc
}

// NewCollector builds a Collector that reads snapshots from state.
func NewCollector(state *cache.State) *Collector {
	descs := make(map[string]*prometheus.Desc, len(All))
	for _, s := range All {
		descs[s.Name] = prometheus.NewDesc(s.Name, s.Help, s.Labels, nil)
	}
	return &Collector{state: state, descs: descs}
}

// Describe sends every registered descriptor to ch.
func (c *Collector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range c.descs {
		ch <- d
	}
}

// Collect emits one metric family per series based on the current snapshot.
// If no payload has been received yet, Collect is a no-op — this keeps the
// /metrics endpoint quiet until the exporter has meaningful data.
func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	payload, ready, _ := c.state.Snapshot()
	if !ready {
		return
	}
	c.emitGeneral(ch, payload.General)
	c.emitVisitors(ch, payload.Visitors)
	c.emitEndpoints(ch, payload.Requests, EndpointKindDynamic)
	c.emitEndpoints(ch, payload.StaticRequests, EndpointKindStatic)
	c.emitEndpoints(ch, payload.NotFound, EndpointKindNotFound)
	c.emitHosts(ch, payload.Hosts)
	c.emitGrouped(ch, payload.OS, OSHits, OSVisitors, OSBytes)
	c.emitGrouped(ch, payload.Browsers, BrowserHits, BrowserVisitors, BrowserBytes)
	c.emitVisitTime(ch, payload.VisitTime)
	c.emitReferrers(ch, payload.ReferringSites)
	c.emitGrouped(ch, payload.StatusCodes, StatusHits, StatusVisitors, StatusBytes)
}

func (c *Collector) gauge(ch chan<- prometheus.Metric, name string, value float64, labels ...string) {
	ch <- prometheus.MustNewConstMetric(c.descs[name], prometheus.GaugeValue, value, labels...)
}

func (c *Collector) emitGeneral(ch chan<- prometheus.Metric, g parser.General) {
	c.gauge(ch, Requests.Name, float64(g.TotalRequests))
	c.gauge(ch, ValidRequests.Name, float64(g.ValidRequests))
	c.gauge(ch, FailedRequests.Name, float64(g.FailedRequests))
	c.gauge(ch, UniqueVisitors.Name, float64(g.UniqueVisitors))
	c.gauge(ch, UniqueFiles.Name, float64(g.UniqueFiles))
	c.gauge(ch, UniqueReferrers.Name, float64(g.UniqueReferrers))
	c.gauge(ch, UniqueNotFound.Name, float64(g.UniqueNotFound))
	c.gauge(ch, UniqueStaticFiles.Name, float64(g.UniqueStaticFiles))
	c.gauge(ch, ExcludedHits.Name, float64(g.ExcludedHits))
	c.gauge(ch, BandwidthBytes.Name, float64(g.Bandwidth))
	c.gauge(ch, LogSizeBytes.Name, float64(g.LogSize))
	c.gauge(ch, GenerationSeconds.Name, float64(g.GenerationTime))

	var logPath string
	if len(g.LogPath) > 0 {
		logPath = g.LogPath[0]
	}
	c.gauge(ch, Info.Name, 1, logPath, g.StartDate, g.EndDate, g.DateTime)
}

func (c *Collector) emitVisitors(ch chan<- prometheus.Metric, p parser.Panel) {
	for _, r := range p.Data {
		c.gauge(ch, VisitorsHits.Name, float64(r.Hits.Count), r.Data)
		c.gauge(ch, VisitorsUnique.Name, float64(r.Visitors.Count), r.Data)
		c.gauge(ch, VisitorsBytes.Name, float64(r.Bytes.Count), r.Data)
	}
}

func (c *Collector) emitEndpoints(ch chan<- prometheus.Metric, p parser.Panel, kind string) {
	for _, r := range p.Data {
		c.gauge(ch, EndpointHits.Name, float64(r.Hits.Count), kind, r.Data, r.Method, r.Protocol)
		c.gauge(ch, EndpointVisitors.Name, float64(r.Visitors.Count), kind, r.Data, r.Method, r.Protocol)
		c.gauge(ch, EndpointBytes.Name, float64(r.Bytes.Count), kind, r.Data, r.Method, r.Protocol)
	}
}

func (c *Collector) emitHosts(ch chan<- prometheus.Metric, p parser.Panel) {
	for _, r := range p.Data {
		c.gauge(ch, HostHits.Name, float64(r.Hits.Count), r.Data)
		c.gauge(ch, HostVisitors.Name, float64(r.Visitors.Count), r.Data)
		c.gauge(ch, HostBytes.Name, float64(r.Bytes.Count), r.Data)
	}
}

// emitGrouped handles panels that use the {parent, items[]} shape (os,
// browsers, status_codes). Series are emitted at the leaf level to avoid
// double-counting: rows with items export one series per item labeled with the
// parent's data as group; rows without items export a single series with
// group == data.
func (c *Collector) emitGrouped(ch chan<- prometheus.Metric, p parser.Panel, hits, visitors, bytes Series) {
	for _, group := range p.Data {
		if len(group.Items) == 0 {
			c.gauge(ch, hits.Name, float64(group.Hits.Count), group.Data, group.Data)
			c.gauge(ch, visitors.Name, float64(group.Visitors.Count), group.Data, group.Data)
			c.gauge(ch, bytes.Name, float64(group.Bytes.Count), group.Data, group.Data)
			continue
		}
		for _, item := range group.Items {
			c.gauge(ch, hits.Name, float64(item.Hits.Count), group.Data, item.Data)
			c.gauge(ch, visitors.Name, float64(item.Visitors.Count), group.Data, item.Data)
			c.gauge(ch, bytes.Name, float64(item.Bytes.Count), group.Data, item.Data)
		}
	}
}

func (c *Collector) emitVisitTime(ch chan<- prometheus.Metric, p parser.Panel) {
	for _, r := range p.Data {
		c.gauge(ch, HourHits.Name, float64(r.Hits.Count), r.Data)
		c.gauge(ch, HourVisitors.Name, float64(r.Visitors.Count), r.Data)
		c.gauge(ch, HourBytes.Name, float64(r.Bytes.Count), r.Data)
	}
}

func (c *Collector) emitReferrers(ch chan<- prometheus.Metric, p parser.Panel) {
	for _, r := range p.Data {
		c.gauge(ch, ReferrerHits.Name, float64(r.Hits.Count), r.Data)
		c.gauge(ch, ReferrerVisitors.Name, float64(r.Visitors.Count), r.Data)
		c.gauge(ch, ReferrerBytes.Name, float64(r.Bytes.Count), r.Data)
	}
}
