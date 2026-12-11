// Package parser defines the Go types that model the GoAccess WebSocket JSON payload.
//
// The payload is a single JSON object with a `general` block plus one entry per
// panel (visitors, requests, static_requests, not_found, hosts, os, browsers,
// visit_time, referring_sites, status_codes). Every panel shares the same
// {metadata, data[]} shape.
package parser

import (
	"strconv"
	"strings"
)

// Payload is the top-level GoAccess dashboard message.
type Payload struct {
	General        General `json:"general"`
	Visitors       Panel   `json:"visitors"`
	Requests       Panel   `json:"requests"`
	StaticRequests Panel   `json:"static_requests"`
	NotFound       Panel   `json:"not_found"`
	Hosts          Panel   `json:"hosts"`
	OS             Panel   `json:"os"`
	Browsers       Panel   `json:"browsers"`
	VisitTime      Panel   `json:"visit_time"`
	ReferringSites Panel   `json:"referring_sites"`
	StatusCodes    Panel   `json:"status_codes"`
}

// General holds the aggregate summary for the current log window.
type General struct {
	StartDate         string   `json:"start_date"`
	EndDate           string   `json:"end_date"`
	DateTime          string   `json:"date_time"`
	TotalRequests     uint64   `json:"total_requests"`
	ValidRequests     uint64   `json:"valid_requests"`
	FailedRequests    uint64   `json:"failed_requests"`
	GenerationTime    uint64   `json:"generation_time"`
	UniqueVisitors    uint64   `json:"unique_visitors"`
	UniqueFiles       uint64   `json:"unique_files"`
	ExcludedHits      uint64   `json:"excluded_hits"`
	UniqueReferrers   uint64   `json:"unique_referrers"`
	UniqueNotFound    uint64   `json:"unique_not_found"`
	UniqueStaticFiles uint64   `json:"unique_static_files"`
	LogSize           uint64   `json:"log_size"`
	Bandwidth         uint64   `json:"bandwidth"`
	LogPath           []string `json:"log_path"`
}

// Panel is the common {metadata, data[]} envelope used by every non-general block.
type Panel struct {
	Metadata PanelMetadata `json:"metadata"`
	Data     []Row         `json:"data"`
}

// PanelMetadata carries the aggregate statistics for a panel.
type PanelMetadata struct {
	Bytes    Stat     `json:"bytes"`
	Visitors Stat     `json:"visitors"`
	Hits     Stat     `json:"hits"`
	Data     DataStat `json:"data"`
}

// Stat is the standard aggregate shape (total/avg/max/min) used by metadata.
//
// Each aggregate is a StatValue object rather than a scalar: GoAccess wraps
// even totals in {value, percent} so the wire format can carry both the number
// and its share of the panel in a single field.
type Stat struct {
	Total StatValue `json:"total"`
	Avg   StatValue `json:"avg"`
	Max   StatValue `json:"max"`
	Min   StatValue `json:"min"`
}

// DataStat only exposes the count of distinct rows for a panel.
type DataStat struct {
	Total StatValue `json:"total"`
}

// StatValue is the {value, percent} envelope GoAccess uses for metadata
// aggregates. `percent` is empty on total entries and populated on avg/max/min.
type StatValue struct {
	Value   uint64  `json:"value"`
	Percent Percent `json:"percent,omitempty"`
}

// Row is a single entry inside Panel.Data.
//
// Method and Protocol are only populated on the requests, static_requests and
// not_found panels. Items is only populated on grouped panels (os, browsers,
// status_codes) where each top-level row aggregates a set of child entries.
type Row struct {
	Hits     Counter `json:"hits"`
	Visitors Counter `json:"visitors"`
	Bytes    Counter `json:"bytes"`
	Data     string  `json:"data"`
	Method   string  `json:"method,omitempty"`
	Protocol string  `json:"protocol,omitempty"`
	Items    []Row   `json:"items,omitempty"`
}

// Counter pairs a raw count with the percentage GoAccess reports alongside it.
type Counter struct {
	Count   uint64  `json:"count"`
	Percent Percent `json:"percent"`
}

// Percent parses GoAccess percent strings (e.g. "00.30") into a float64.
//
// GoAccess emits percentages as zero-padded quoted strings, so the standard
// json decoder cannot unmarshal them into a numeric field directly.
type Percent float64

// UnmarshalJSON decodes a quoted numeric string into a Percent.
func (p *Percent) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" {
		*p = 0
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*p = Percent(v)
	return nil
}

// Float returns the percentage as a plain float64.
func (p Percent) Float() float64 { return float64(p) }
