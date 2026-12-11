# GoAccess Metrics to Prometheus

## Thinking

I actually think this can become a very nice project.

One thing I would change from your initial idea is **how Grafana receives the data**.

Grafana is almost never the system that receives pushed data. It **queries** a datasource (Prometheus, InfluxDB, VictoriaMetrics, PostgreSQL, etc.). So instead of making your Go service answer Grafana-specific requests, I'd make it expose a **Prometheus endpoint**. This gives you:

* zero Grafana plugins
* native Grafana compatibility
* alerting
* recording rules
* PromQL
* future compatibility with AlertManager

The exporter would receive **pushes** from GoAccess (through the WebSocket), but Grafana would **pull** metrics through Prometheus.

## Architecture

```text
                         websocket
                  ws://localhost:7890
                           │
                           ▼
                   GoAccess Exporter
               ┌─────────────────────┐
               │ WebSocket Client     │
               │ GoAccess Parser      │
               │ Metric Cache         │
               │ Prometheus Exporter  │
               └─────────────────────┘
                           │
                    HTTP :9105/metrics
                           │
                           ▼
                     Prometheus
                           │
                           ▼
                        Grafana
```

The exporter has two responsibilities:

1. Keep a permanent WebSocket connection to GoAccess.
2. Maintain the latest analytics in memory and expose them as Prometheus metrics.

---

# Project layout

I'd organize it like this:

```
goaccess-exporter/

cmd/
    exporter/
        main.go

internal/

    websocket/
        client.go
        reconnect.go

    parser/
        parser.go
        models.go

    metrics/
        registry.go
        collectors.go

    cache/
        state.go

    config/
        config.go

    http/
        server.go

pkg/
    goaccess/

go.mod
```

---

# Internal pipeline

```
GoAccess
    │
    ▼
WebSocket Client
    │
    ▼
JSON Parser
    │
    ▼
State Cache
    │
    ▼
Prometheus Registry
    │
    ▼
/metrics
```

Notice there is **no database**.

Everything lives in RAM because GoAccess is already maintaining the state.

---

# State

Imagine GoAccess sends

```json
{
  "requests": 19384,
  "visitors": 981,
  "bandwidth": 923489234,
  "status_codes": {
      "200": 19032,
      "404": 122
  },
  "browsers":[...],
  "hosts":[...]
}
```

The exporter updates

```go
type State struct {

    Requests uint64

    Visitors uint64

    Bandwidth uint64

    Status map[string]uint64

    Browsers map[string]uint64

    Endpoints map[string]uint64

    Hosts map[string]uint64

    Methods map[string]uint64

    Referrers map[string]uint64

    LastUpdate time.Time
}
```

protected with an `RWMutex`.

---

# Prometheus metrics

This is where it becomes powerful.

Instead of exposing only totals:

```
goaccess_requests_total
```

I'd expose labels.

```
goaccess_requests_total

goaccess_visitors_total

goaccess_bandwidth_bytes

goaccess_status_total{code="200"}

goaccess_status_total{code="404"}

goaccess_browser_total{browser="Chrome"}

goaccess_os_total{os="Linux"}

goaccess_method_total{method="POST"}

goaccess_host_total{host="10.10.0.5"}

goaccess_endpoint_total{
    endpoint="/api/login"
}

goaccess_404_total{
    endpoint="/favicon.ico"
}

goaccess_referrer_total{
    referrer="google.com"
}
```

Grafana immediately knows how to build tables, pie charts, bar gauges, etc.

---

# WebSocket package

```
type Client struct {

    Conn *websocket.Conn

    URL string

    Messages chan []byte
}
```

Loop forever

```
connect

↓

read JSON

↓

publish to parser

↓

connection lost?

↓

exponential backoff

↓

reconnect
```

---

# Parser package

Parser only converts GoAccess JSON into Go structs.

```
type Dashboard struct {

    General ...

    Visitors ...

    Requests ...

    StatusCodes ...

    Browsers ...

    NotFound ...

}
```

No Prometheus code here.

---

# Metrics package

This package only translates State → Prometheus.

For example

```
func Collect(ch chan<- prometheus.Metric)
```

reads

```
state.Status["404"]
```

and exports

```
goaccess_status_total{code="404"} 321
```

---

# Why not Pushgateway?

Because GoAccess already pushes.

Your exporter becomes the gateway.

```
GoAccess

↓

Exporter

↓

Prometheus
```

No extra component.

---

# Nice features

I'd also include:

## Automatic reconnect

If GoAccess restarts

```
retry 1s

retry 2s

retry 5s

retry 10s
```

without restarting the exporter.

---

## Health endpoint

```
GET /health
```

returns

```json
{
    "connected":true,
    "last_message":"2026-07-01T20:13:04Z",
    "uptime":"5h22m"
}
```

---

## Ready endpoint

```
GET /ready
```

Only returns HTTP 200 after the first successful WebSocket message.

Perfect for Kubernetes.

---

## Metrics endpoint

```
GET /metrics
```

Standard Prometheus.

---

## Config file

```yaml
websocket:
  url: ws://localhost:7890

http:
  listen: :9105

reconnect:
  initial: 1s
  max: 30s
```

---

## Logging

Using `log/slog`

```
INFO Connected to GoAccess

INFO Received dashboard update

WARN WebSocket disconnected

INFO Reconnecting...

INFO Connected
```

---

## One challenge

The only unknown is the **WebSocket payload format**. GoAccess's HTML client understands it, but it's not formally documented as a stable public API. Before designing the parser, I'd inspect the messages being sent on `ws://localhost:7890` to determine whether they're full dashboard snapshots or incremental updates.

If they're snapshots, the exporter is straightforward. If they're incremental updates, the exporter will need to maintain more internal state to reconstruct the complete metrics.

I think this exporter is valuable enough to be a standalone open-source project. It would let anyone using GoAccess instantly visualize its analytics in Grafana without reprocessing Nginx logs, leveraging GoAccess as the analytics engine and Prometheus as the metrics interface.

### The Payload

This is a possible json payload GoAccess use to send

- The payload is to big to have here, this one can be find at `docs/goaccess-payload.json`
