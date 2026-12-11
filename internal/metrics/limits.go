package metrics

import (
	"fmt"
	"hash/fnv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultMaxRowsPerPanel  = 100
	DefaultMaxItemsPerGroup = 100
	DefaultMaxLabelValueLen = 256
	DefaultMaxTotalSeries   = 5000
)

// Limits bounds metric emission to prevent cardinality/memory blowups from
// unexpectedly large or malicious upstream payloads.
type Limits struct {
	MaxRowsPerPanel  int
	MaxItemsPerGroup int
	MaxLabelValueLen int
	MaxTotalSeries   int
}

func DefaultLimits() Limits {
	return Limits{
		MaxRowsPerPanel:  DefaultMaxRowsPerPanel,
		MaxItemsPerGroup: DefaultMaxItemsPerGroup,
		MaxLabelValueLen: DefaultMaxLabelValueLen,
		MaxTotalSeries:   DefaultMaxTotalSeries,
	}
}

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxRowsPerPanel <= 0 {
		l.MaxRowsPerPanel = d.MaxRowsPerPanel
	}
	if l.MaxItemsPerGroup <= 0 {
		l.MaxItemsPerGroup = d.MaxItemsPerGroup
	}
	if l.MaxLabelValueLen <= 0 {
		l.MaxLabelValueLen = d.MaxLabelValueLen
	}
	if l.MaxTotalSeries <= 0 {
		l.MaxTotalSeries = d.MaxTotalSeries
	}
	return l
}

func sanitizeLabelValue(v string, maxLen int) string {
	if maxLen <= 0 {
		maxLen = DefaultMaxLabelValueLen
	}
	// Prometheus label values must be valid UTF-8; also strip control chars.
	if !utf8.ValidString(v) {
		v = strings.ToValidUTF8(v, "\uFFFD")
	}
	v = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r == '\r' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, v)
	v = strings.TrimSpace(v)
	if len(v) <= maxLen {
		return v
	}
	// Include a short hash to avoid collisions when many values share a prefix.
	h := fnv.New32a()
	_, _ = h.Write([]byte(v))
	suffix := fmt.Sprintf("#%08x", h.Sum32())
	marker := "...(truncated)"
	keep := maxLen - len(marker) - len(suffix)
	if keep < 0 {
		// Extremely small maxLen: fall back to hash-only/trim.
		if len(suffix) <= maxLen {
			return suffix
		}
		return v[:maxLen]
	}
	cut := keep
	for cut > 0 && !utf8.RuneStart(v[cut]) {
		cut--
	}
	return v[:cut] + marker + suffix
}
