// Command probe connects to a GoAccess WebSocket, reads one dashboard message
// and decodes it with the parser contract to verify the schema against live
// data. It reports the payload size, any unmapped top-level keys, and a short
// summary per panel.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"gitlab-clz/calzzapato/goaccess-exporter/internal/parser"
	ws "gitlab-clz/calzzapato/goaccess-exporter/internal/websocket"
)

var knownTopLevel = map[string]bool{
	"general": true, "visitors": true, "requests": true, "static_requests": true,
	"not_found": true, "hosts": true, "os": true, "browsers": true,
	"visit_time": true, "referring_sites": true, "status_codes": true,
}

func main() {
	url := flag.String("url", "ws://localhost:7890", "GoAccess WebSocket URL")
	timeout := flag.Duration("timeout", 30*time.Second, "how long to wait for the first message")
	dump := flag.String("dump", "", "if set, write the raw JSON payload to this path")
	flag.Parse()

	if err := run(*url, *timeout, *dump); err != nil {
		log.Fatal(err)
	}
}

func run(url string, timeout time.Duration, dump string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	client := ws.New(url)
	conn, err := client.Dial(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	fmt.Fprintf(os.Stderr, "connected to %s, waiting for first payload (timeout %s)...\n", url, timeout)

	raw, err := conn.Read(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "received frame: %d bytes\n\n", len(raw))

	if dump != "" {
		if err := os.WriteFile(dump, raw, 0o644); err != nil {
			return fmt.Errorf("write dump: %w", err)
		}
		fmt.Fprintf(os.Stderr, "raw payload written to %s\n\n", dump)
	}

	var payload parser.Payload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("decode with contract: %w", err)
	}

	var generic map[string]json.RawMessage
	if err := json.Unmarshal(raw, &generic); err != nil {
		return fmt.Errorf("decode as generic map: %w", err)
	}

	reportUnknownKeys(generic)
	printSummary(payload)
	return nil
}

func reportUnknownKeys(m map[string]json.RawMessage) {
	var unknown []string
	for k := range m {
		if !knownTopLevel[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		fmt.Fprintf(os.Stderr, "warning: unmapped top-level keys: %v\n\n", unknown)
	}
}

func printSummary(p parser.Payload) {
	g := p.General
	fmt.Println("== general ==")
	fmt.Printf("  window          : %s → %s (updated %s)\n", g.StartDate, g.EndDate, g.DateTime)
	fmt.Printf("  log_path        : %v\n", g.LogPath)
	fmt.Printf("  total_requests  : %d (valid=%d, failed=%d)\n", g.TotalRequests, g.ValidRequests, g.FailedRequests)
	fmt.Printf("  unique_visitors : %d\n", g.UniqueVisitors)
	fmt.Printf("  bandwidth       : %d bytes (%d MiB)\n", g.Bandwidth, g.Bandwidth>>20)
	fmt.Printf("  log_size        : %d bytes\n", g.LogSize)
	fmt.Printf("  gen_time        : %ds\n", g.GenerationTime)
	fmt.Println()

	panels := []struct {
		name string
		p    parser.Panel
	}{
		{"visitors", p.Visitors},
		{"requests", p.Requests},
		{"static_requests", p.StaticRequests},
		{"not_found", p.NotFound},
		{"hosts", p.Hosts},
		{"os", p.OS},
		{"browsers", p.Browsers},
		{"visit_time", p.VisitTime},
		{"referring_sites", p.ReferringSites},
		{"status_codes", p.StatusCodes},
	}
	for _, panel := range panels {
		fmt.Printf("== %-16s hits.total=%-12d rows=%d\n",
			panel.name, panel.p.Metadata.Hits.Total.Value, len(panel.p.Data))
		if len(panel.p.Data) == 0 {
			continue
		}
		r := panel.p.Data[0]
		extra := ""
		if r.Method != "" || r.Protocol != "" {
			extra = fmt.Sprintf(" [%s %s]", r.Method, r.Protocol)
		}
		items := ""
		if len(r.Items) > 0 {
			items = fmt.Sprintf(" items=%d", len(r.Items))
		}
		fmt.Printf("   top row: hits=%d visitors=%d bytes=%d %q%s%s\n",
			r.Hits.Count, r.Visitors.Count, r.Bytes.Count, r.Data, extra, items)
	}
}
