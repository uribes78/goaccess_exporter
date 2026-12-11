package metrics

import (
	"sync/atomic"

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
	state    *cache.State
	descs    map[string]*prometheus.Desc
	limits   Limits
	exporter *ExporterMetrics

	emittedSeries atomic.Int64
	droppedRows   atomic.Int64
	droppedSeries atomic.Int64
}

// CollectorStats reports defensive limits/drops from the last collect.
type CollectorStats struct {
	EmittedSeries int64
	DroppedRows   int64
	DroppedSeries int64
}

// NewCollector builds a Collector that reads snapshots from state.
func NewCollector(state *cache.State) *Collector {
	return NewCollectorWithLimits(state, DefaultLimits())
}

// NewCollectorWithLimits builds a Collector with explicit defensive limits.
func NewCollectorWithLimits(state *cache.State, limits Limits) *Collector {
	descs := make(map[string]*prometheus.Desc, len(All))
	for _, s := range All {
		descs[s.Name] = prometheus.NewDesc(s.Name, s.Help, s.Labels, nil)
	}
	return &Collector{state: state, descs: descs, limits: limits.withDefaults()}
}

// SetExporterMetrics attaches optional self-metrics updated during collection.
func (c *Collector) SetExporterMetrics(m *ExporterMetrics) {
	c.exporter = m
}

// Stats returns counters from the most recent Collect call.
func (c *Collector) Stats() CollectorStats {
	return CollectorStats{
		EmittedSeries: c.emittedSeries.Load(),
		DroppedRows:   c.droppedRows.Load(),
		DroppedSeries: c.droppedSeries.Load(),
	}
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
	var emitted, droppedRows, droppedSeries int64
	ctx := &collectCtx{
		ch:      ch,
		descs:   c.descs,
		limits:  c.limits,
		emitted: &emitted,
		dropped: &droppedRows,
		capped:  &droppedSeries,
	}

	ctx.emitGeneral(payload.General)
	ctx.emitVisitors(payload.Visitors)
	ctx.emitEndpoints(payload.Requests, EndpointKindDynamic)
	ctx.emitEndpoints(payload.StaticRequests, EndpointKindStatic)
	ctx.emitEndpoints(payload.NotFound, EndpointKindNotFound)
	ctx.emitHosts(payload.Hosts)
	ctx.emitGrouped(payload.OS, OSHits, OSVisitors, OSBytes)
	ctx.emitGrouped(payload.Browsers, BrowserHits, BrowserVisitors, BrowserBytes)
	ctx.emitVisitTime(payload.VisitTime)
	ctx.emitReferrers(payload.ReferringSites)
	ctx.emitGrouped(payload.StatusCodes, StatusHits, StatusVisitors, StatusBytes)

	c.emittedSeries.Store(emitted)
	c.droppedRows.Store(droppedRows)
	c.droppedSeries.Store(droppedSeries)
	if c.exporter != nil {
		c.exporter.LastEmittedSeries.Set(float64(emitted))
		c.exporter.LastDroppedRows.Set(float64(droppedRows))
		c.exporter.LastDroppedSeries.Set(float64(droppedSeries))
	}
}

type collectCtx struct {
	ch      chan<- prometheus.Metric
	descs   map[string]*prometheus.Desc
	limits  Limits
	emitted *int64
	dropped *int64
	capped  *int64
}

func (c *collectCtx) canEmit() bool {
	return *c.emitted < int64(c.limits.MaxTotalSeries)
}

func (c *collectCtx) gauge(name string, value float64, labels ...string) {
	if !c.canEmit() {
		*c.capped++
		return
	}
	desc, ok := c.descs[name]
	if !ok {
		return
	}
	sanitized := make([]string, len(labels))
	for i, v := range labels {
		sanitized[i] = sanitizeLabelValue(v, c.limits.MaxLabelValueLen)
	}
	c.ch <- prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, value, sanitized...)
	*c.emitted++
}

func (c *collectCtx) emitGeneral(g parser.General) {
	c.gauge(Requests.Name, float64(g.TotalRequests))
	c.gauge(ValidRequests.Name, float64(g.ValidRequests))
	c.gauge(FailedRequests.Name, float64(g.FailedRequests))
	c.gauge(UniqueVisitors.Name, float64(g.UniqueVisitors))
	c.gauge(UniqueFiles.Name, float64(g.UniqueFiles))
	c.gauge(UniqueReferrers.Name, float64(g.UniqueReferrers))
	c.gauge(UniqueNotFound.Name, float64(g.UniqueNotFound))
	c.gauge(UniqueStaticFiles.Name, float64(g.UniqueStaticFiles))
	c.gauge(ExcludedHits.Name, float64(g.ExcludedHits))
	c.gauge(BandwidthBytes.Name, float64(g.Bandwidth))
	c.gauge(LogSizeBytes.Name, float64(g.LogSize))
	c.gauge(GenerationSeconds.Name, float64(g.GenerationTime))

	var logPath string
	if len(g.LogPath) > 0 {
		logPath = g.LogPath[0]
	}
	c.gauge(Info.Name, 1, logPath, g.StartDate, g.EndDate, g.DateTime)
}

func (c *collectCtx) emitVisitors(p parser.Panel) {
	for i, r := range p.Data {
		if i >= c.limits.MaxRowsPerPanel {
			*c.dropped += int64(len(p.Data) - i)
			return
		}
		c.gauge(VisitorsHits.Name, float64(r.Hits.Count), r.Data)
		c.gauge(VisitorsUnique.Name, float64(r.Visitors.Count), r.Data)
		c.gauge(VisitorsBytes.Name, float64(r.Bytes.Count), r.Data)
	}
}

func (c *collectCtx) emitEndpoints(p parser.Panel, kind string) {
	for i, r := range p.Data {
		if i >= c.limits.MaxRowsPerPanel {
			*c.dropped += int64(len(p.Data) - i)
			return
		}
		c.gauge(EndpointHits.Name, float64(r.Hits.Count), kind, r.Data, r.Method, r.Protocol)
		c.gauge(EndpointVisitors.Name, float64(r.Visitors.Count), kind, r.Data, r.Method, r.Protocol)
		c.gauge(EndpointBytes.Name, float64(r.Bytes.Count), kind, r.Data, r.Method, r.Protocol)
	}
}

func (c *collectCtx) emitHosts(p parser.Panel) {
	for i, r := range p.Data {
		if i >= c.limits.MaxRowsPerPanel {
			*c.dropped += int64(len(p.Data) - i)
			return
		}
		c.gauge(HostHits.Name, float64(r.Hits.Count), r.Data)
		c.gauge(HostVisitors.Name, float64(r.Visitors.Count), r.Data)
		c.gauge(HostBytes.Name, float64(r.Bytes.Count), r.Data)
	}
}

// emitGrouped handles panels that use the {parent, items[]} shape (os,
// browsers, status_codes). Series are emitted at the leaf level to avoid
// double-counting: rows with items export one series per item labeled with the
// parent's data as group; rows without items export a single series with
// group == data.
func (c *collectCtx) emitGrouped(p parser.Panel, hits, visitors, bytes Series) {
	for i, group := range p.Data {
		if i >= c.limits.MaxRowsPerPanel {
			*c.dropped += int64(len(p.Data) - i)
			return
		}
		if len(group.Items) == 0 {
			c.gauge(hits.Name, float64(group.Hits.Count), group.Data, group.Data)
			c.gauge(visitors.Name, float64(group.Visitors.Count), group.Data, group.Data)
			c.gauge(bytes.Name, float64(group.Bytes.Count), group.Data, group.Data)
			continue
		}
		for j, item := range group.Items {
			if j >= c.limits.MaxItemsPerGroup {
				*c.dropped += int64(len(group.Items) - j)
				break
			}
			c.gauge(hits.Name, float64(item.Hits.Count), group.Data, item.Data)
			c.gauge(visitors.Name, float64(item.Visitors.Count), group.Data, item.Data)
			c.gauge(bytes.Name, float64(item.Bytes.Count), group.Data, item.Data)
		}
	}
}

func (c *collectCtx) emitVisitTime(p parser.Panel) {
	for i, r := range p.Data {
		if i >= c.limits.MaxRowsPerPanel {
			*c.dropped += int64(len(p.Data) - i)
			return
		}
		c.gauge(HourHits.Name, float64(r.Hits.Count), r.Data)
		c.gauge(HourVisitors.Name, float64(r.Visitors.Count), r.Data)
		c.gauge(HourBytes.Name, float64(r.Bytes.Count), r.Data)
	}
}

func (c *collectCtx) emitReferrers(p parser.Panel) {
	for i, r := range p.Data {
		if i >= c.limits.MaxRowsPerPanel {
			*c.dropped += int64(len(p.Data) - i)
			return
		}
		c.gauge(ReferrerHits.Name, float64(r.Hits.Count), r.Data)
		c.gauge(ReferrerVisitors.Name, float64(r.Visitors.Count), r.Data)
		c.gauge(ReferrerBytes.Name, float64(r.Bytes.Count), r.Data)
	}
}
