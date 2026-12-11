package parser_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/parser"
)

// TestPayloadDecode validates the parser contract against the fixture captured
// from a real GoAccess dashboard (docs source of truth).
func TestPayloadDecode(t *testing.T) {
	// Fixture lives at the repository root; walk up from internal/parser/.
	path := filepath.Join("..", "..", "goaccess-payload.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture not available (%v) — run against a live WebSocket instead", err)
	}

	var p parser.Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("decode payload: %v", err)
	}

	if p.General.TotalRequests == 0 {
		t.Errorf("general.total_requests should be > 0")
	}
	if len(p.General.LogPath) == 0 {
		t.Errorf("general.log_path should be non-empty")
	}

	if len(p.Requests.Data) == 0 {
		t.Fatal("requests.data should be non-empty")
	}
	if p.Requests.Data[0].Method == "" || p.Requests.Data[0].Protocol == "" {
		t.Errorf("requests rows should carry method+protocol, got %+v", p.Requests.Data[0])
	}

	if len(p.OS.Data) == 0 || len(p.OS.Data[0].Items) == 0 {
		t.Errorf("os.data[0].items should be populated (grouped panel)")
	}
	if len(p.StatusCodes.Data) == 0 || len(p.StatusCodes.Data[0].Items) == 0 {
		t.Errorf("status_codes.data[0].items should be populated (grouped panel)")
	}

	// Percent decoding: values like "00.30" must round-trip to float.
	if len(p.Visitors.Data) == 0 {
		t.Fatal("visitors.data should be non-empty")
	}
	if got := p.Visitors.Data[0].Hits.Percent.Float(); got <= 0 {
		t.Errorf("visitors.data[0].hits.percent should be > 0, got %v", got)
	}
}

// TestPercentUnmarshal exercises edge cases for the custom percent decoder.
func TestPercentUnmarshal(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{`"00.30"`, 0.30},
		{`"78.10"`, 78.10},
		{`""`, 0},
		{`"0"`, 0},
	}
	for _, tc := range cases {
		var got parser.Percent
		if err := json.Unmarshal([]byte(tc.in), &got); err != nil {
			t.Errorf("unmarshal %q: %v", tc.in, err)
			continue
		}
		if got.Float() != tc.want {
			t.Errorf("unmarshal %q: got %v want %v", tc.in, got.Float(), tc.want)
		}
	}
}
