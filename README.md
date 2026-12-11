# GoAccess Exporter

Puente entre [GoAccess](https://goaccess.io/) y [Prometheus](https://prometheus.io/). Se conecta al WebSocket del dashboard en tiempo real de GoAccess, mantiene la última snapshot en memoria y la expone como métricas Prometheus listas para scrapear y graficar en Grafana.

- Sin base de datos: todo el estado vive en RAM porque GoAccess ya es la fuente autoritativa.
- Reconexión automática con backoff exponencial ante caídas del WebSocket.
- Endpoints `/metrics`, `/health` y `/ready`.
- Binario estático (sin dependencias runtime), cross-compila trivialmente desde macOS a Linux.

---

## Tabla de contenidos

- [Arquitectura](#arquitectura)
- [Requisitos](#requisitos)
- [Estructura del proyecto](#estructura-del-proyecto)
- [Compilación](#compilación)
- [Testing](#testing)
- [Configuración](#configuración)
- [Endpoints HTTP](#endpoints-http)
- [Instalación en el servidor](#instalación-en-el-servidor)
- [Integración con Prometheus](#integración-con-prometheus)
- [Integración con Grafana](#integración-con-grafana)
- [Contrato de métricas](#contrato-de-métricas)
- [Queries de ejemplo](#queries-de-ejemplo)
- [Troubleshooting](#troubleshooting)

---

## Arquitectura

```
                          websocket
                    ws://localhost:7890
                             │
                             ▼
                    goaccess-exporter
              ┌───────────────────────────┐
              │  WebSocket client         │
              │  JSON parser              │
              │  Cache (RWMutex)          │
              │  Prometheus collector     │
              └───────────────────────────┘
                             │
                       HTTP :9105
                    /metrics  /health  /ready
                             │
                             ▼
                         Prometheus
                             │
                             ▼
                          Grafana
```

Pipeline interno por cada frame del WebSocket:

```
WebSocket frame (JSON)
        │
        ▼
parser.Payload        (internal/parser)
        │
        ▼
cache.State.Set()     (internal/cache)
        │
        ▼
Prometheus scrape
        │
        ▼
metrics.Collector.Collect()  (internal/metrics)
```

---

## Requisitos

| Componente | Versión mínima | Notas |
|---|---|---|
| Go | 1.26 | Sólo para compilar. El binario final es estático (`CGO_ENABLED=0`). |
| GoAccess | 1.4+ | Debe correr con dashboard WebSocket habilitado (`--real-time-html`). |
| Prometheus | 2.30+ | Para scrapear `/metrics`. |
| Grafana | 9.0+ | Opcional, para importar el dashboard incluido. |

### Habilitar GoAccess en modo real-time

En el servidor donde ya corre nginx/apache, GoAccess se lanza así (ejemplo típico):

```bash
goaccess /var/log/nginx/access.log \
  --log-format=COMBINED \
  --real-time-html \
  --ws-url=ws://127.0.0.1:7890 \
  --output=/var/www/html/report.html \
  --daemonize
```

Confirmar que el puerto está escuchando:

```bash
sudo ss -tlnp | grep 7890
```

---

## Estructura del proyecto

```
goaccess_exporter/
├── cmd/
│   ├── exporter/         # binario principal
│   └── probe/            # herramienta de verificación contra un WS real
├── internal/
│   ├── cache/            # snapshot thread-safe (RWMutex)
│   ├── config/           # loader YAML con defaults
│   ├── http/             # servidor /metrics /health /ready
│   ├── metrics/          # esquema + colector Prometheus
│   ├── parser/           # decodificación de payload GoAccess
│   └── websocket/        # cliente + runner con reconnect
├── deploy/
│   ├── systemd/          # unit hardened para producción
│   ├── prometheus/       # snippet de scrape_configs
│   └── grafana/          # dashboard importable
├── goaccess-payload.json # fixture capturado del WS real
├── go.mod / go.sum
└── README.md
```

---

## Compilación

### Dependencias del módulo

```bash
go mod download
```

Se descargan automáticamente:

- `github.com/prometheus/client_golang` — cliente Prometheus + handler HTTP.
- `nhooyr.io/websocket` — cliente WebSocket con `context.Context`.
- `gopkg.in/yaml.v3` — parser YAML para la config.

### Desarrollo local (macOS / Linux)

```bash
# Binario nativo para tu SO/arch
go build ./cmd/exporter

# Correrlo directo sin instalar
go run ./cmd/exporter
```

### Cross-compile para servidor Ubuntu (amd64)

```bash
mkdir -p bin
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build \
  -trimpath \
  -ldflags="-s -w" \
  -o bin/goaccess-exporter-linux-amd64 \
  ./cmd/exporter
```

Explicación de flags:

- `GOOS=linux GOARCH=amd64` → target Ubuntu x86_64.
- `CGO_ENABLED=0` → binario 100% estático, corre en cualquier distro.
- `-trimpath` → elimina paths absolutos del build box.
- `-ldflags="-s -w"` → strip símbolos y debug, reduce tamaño ~30%.

Para ARM64 (Raspberry Pi, Ampere): `GOARCH=arm64`. Verificar con `uname -m` en el servidor (`x86_64` → amd64, `aarch64` → arm64).

### Herramienta de verificación

`cmd/probe` conecta al WS, lee un frame, lo decodifica y muestra un resumen. Útil para confirmar conectividad antes de desplegar el exporter completo:

```bash
go run ./cmd/probe -url ws://localhost:7890 -timeout 20s
```

---

## Testing

```bash
go test ./...          # todos los paquetes
go test -v ./internal/metrics/...   # verbose
go vet ./...           # analizador estático
```

Los tests del parser y colector cargan el fixture `goaccess-payload.json` de la raíz del repo. Si lo eliminas o mueves, los tests se saltan (no fallan) para que sigan siendo portables.

---

## Configuración

Formato YAML. Si no se pasa `-config`, se usan defaults sensatos.

```yaml
# /etc/goaccess-exporter/config.yaml
websocket:
  url: ws://localhost:7890
http:
  listen: :9105
reconnect:
  initial: 1s
  max: 30s
api_key: "your-super-secret-api-key-here"
```

| Campo | Default | Descripción |
|---|---|---|
| `websocket.url` | `ws://localhost:7890` | URL del dashboard WebSocket de GoAccess. Debe usar esquema `ws://` o `wss://` (prefiere `wss://` fuera de localhost). |
| `http.listen` | `:9105` | Dirección de escucha del servidor HTTP. Para despliegues locales, considera `127.0.0.1:9105` y/o firewall. |
| `reconnect.initial` | `1s` | Delay inicial tras una desconexión. |
| `reconnect.max` | `30s` | Cap del backoff exponencial. |
| `api_key` | (none) | Clave API para autenticar el endpoint `/metrics`. Si no se especifica, el endpoint es accesible sin autenticación. |

Flags CLI:

```
-config string
      Ruta al YAML de configuración (opcional).
-debug
      Habilita logs a nivel debug.
```

## API Key Authentication

Para habilitar autenticación con clave API para el endpoint `/metrics`, agrega un campo `api_key` a tu archivo de configuración:

```yaml
websocket:
  url: ws://localhost:7890
http:
  listen: 127.0.0.1:9105
reconnect:
  initial: 1s
  max: 30s
api_key: "replace-with-a-random-secret"
```

Cuando se habilita, los clientes deben proporcionar la clave API mediante:
- Encabezado HTTP (recomendado): `X-API-Key: <secret>`
- Encabezado HTTP: `Authorization: Bearer <secret>`
- Parámetro de consulta (compatibilidad legada, no recomendado): `?api_key=<secret>`

Notas de seguridad:
- Prefiere headers en lugar de query params: las URLs pueden filtrarse en logs, proxies o historiales.
- Si Prometheus scrapea remotamente, protege el endpoint con red privada/firewall y/o TLS + auth en reverse proxy.
- Si no se configura `api_key`, `/metrics` queda accesible sin autenticación (útil solo en redes confiables).

---

## Endpoints HTTP

| Endpoint | Método | Respuesta |
|---|---|---|
| `/metrics` | GET | Exposición Prometheus estándar. Emite ~1200-1500 series. |
| `/health` | GET | JSON con `connected`, `ready`, `last_message`, `uptime`. Siempre 200 OK. |
| `/ready` | GET | 200 OK cuando ya se procesó al menos un payload; 503 en caso contrario. Ideal para Kubernetes readiness probe. |

Ejemplo de `/health`:

```json
{
  "connected": true,
  "ready": true,
  "last_message": "2026-07-01T19:29:46Z",
  "uptime": "9s"
}
```

---

## Instalación en el servidor

### 1. Subir el binario

Desde la máquina de desarrollo:

```bash
scp bin/goaccess-exporter-linux-amd64 usuario@servidor:/tmp/
```

En el servidor:

```bash
sudo install -m 0755 /tmp/goaccess-exporter-linux-amd64 /usr/local/bin/goaccess-exporter
```

### 2. Crear usuario del sistema

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin goaccess-exporter
```

### 3. Colocar el archivo de configuración

```bash
sudo mkdir -p /etc/goaccess-exporter
sudo tee /etc/goaccess-exporter/config.yaml >/dev/null <<'EOF'
websocket:
  url: ws://localhost:7890
http:
  listen: :9105
reconnect:
  initial: 1s
  max: 30s
EOF
sudo chown -R root:goaccess-exporter /etc/goaccess-exporter
sudo chmod 0750 /etc/goaccess-exporter
sudo chmod 0640 /etc/goaccess-exporter/config.yaml
```

### 4. Instalar el unit de systemd

```bash
sudo install -m 0644 deploy/systemd/goaccess-exporter.service \
  /etc/systemd/system/goaccess-exporter.service
sudo systemctl daemon-reload
sudo systemctl enable --now goaccess-exporter
```

### 5. Verificar

```bash
systemctl status goaccess-exporter
journalctl -u goaccess-exporter -f          # logs JSON en vivo
curl -s http://localhost:9105/health | jq
curl -s http://localhost:9105/metrics | grep -c '^goaccess_'
```

El unit incluye hardening completo: `NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp`, `MemoryDenyWriteExecute`, sin capabilities y `SystemCallFilter=@system-service`.

---

## Integración con Prometheus

### 1. Editar `prometheus.yml`

Agregar el bloque de `deploy/prometheus/scrape-config.yml` dentro de la sección `scrape_configs:`:

```yaml
scrape_configs:
  - job_name: goaccess
    scrape_interval: 30s
    scrape_timeout: 10s
    metrics_path: /metrics
    static_configs:
      - targets:
          - goaccess-host.example.internal:9105
        labels:
          service: apps-credivale
          env: prod
```

Ajustar:

- `targets` → hostname/IP real del servidor con el exporter.
- Labels `service` y `env` → convención propia. Se agregan a todas las series y son las que usa el dashboard de Grafana para filtrar.
- Si configuraste `api_key`, usa un reverse proxy con TLS/auth o una configuración de scrape segura (no pongas secretos en URLs de consulta). Para acceso local, limita `http.listen` a loopback.

### 2. Validar y recargar

```bash
promtool check config /etc/prometheus/prometheus.yml
sudo systemctl reload prometheus
```

### 3. Verificar el target

En la UI de Prometheus: **Status → Targets** → el job `goaccess` debe aparecer en estado **UP**.

Probar una query en **Graph**:

```promql
goaccess_requests_total
```

---

## Integración con Grafana

### 1. Asegurar el datasource

Grafana debe tener un datasource tipo **Prometheus** ya configurado apuntando a la instancia que scrapea el exporter.

### 2. Importar el dashboard

- Grafana UI → **Dashboards** → **New** → **Import**.
- Subir el archivo `deploy/grafana/dashboard.json` o pegar su contenido.
- Grafana pedirá seleccionar el datasource (variable `DS_PROMETHEUS`).
- **Import**.

### 3. Filtrar por servicio

El dashboard incluye un dropdown **Service** (multi-select) que se alimenta de `label_values(goaccess_requests_total, service)`. Todos los paneles filtran por `{service=~"$service"}`, por lo que si desplegas varios exporters (uno por app), el mismo dashboard sirve para todos.

### 4. Paneles incluidos

- Stats: requests, unique visitors, failed requests (con umbral rojo), bandwidth.
- Timeseries: `deriv(goaccess_requests_total)` → requests/segundo ingresando al log.
- Donuts: status codes, browsers y OS agregados por `group`.
- Bar chart: distribución horaria de hits (0-23).
- Tablas top-20: endpoints dinámicos, hosts, 404s, referrers.

---

## Contrato de métricas

Todas las métricas se exponen como **Gauge** (GoAccess reemplaza, no incrementa, los valores en cada actualización). El sufijo `_total` indica "acumulado dentro de la ventana actual del log", no monotonicidad de counter.

### Del bloque `general`

| Métrica | Descripción |
|---|---|
| `goaccess_requests_total` | Total de requests procesados. |
| `goaccess_valid_requests_total` | Requests válidos. |
| `goaccess_failed_requests_total` | Requests fallidos (líneas mal formadas). |
| `goaccess_unique_visitors_total` | Visitantes únicos. |
| `goaccess_unique_files_total` | Archivos distintos servidos. |
| `goaccess_unique_referrers_total` | Referrers distintos. |
| `goaccess_unique_not_found_total` | URLs 404 distintas. |
| `goaccess_unique_static_files_total` | Archivos estáticos distintos. |
| `goaccess_excluded_hits_total` | Hits excluidos por filtros. |
| `goaccess_bandwidth_bytes` | Bandwidth acumulado (bytes). |
| `goaccess_log_size_bytes` | Tamaño del log fuente. |
| `goaccess_generation_seconds` | Tiempo de generación del último reporte. |
| `goaccess_info{log_path,start_date,end_date,date_time}` | Métrica informativa; valor siempre 1. |

### Por panel

Cada panel produce el trío `hits` / `visitors` / `bytes`:

| Panel | Métricas | Labels |
|---|---|---|
| visitors | `goaccess_visitors_{hits,unique,bytes}` | `date` (YYYYMMDD) |
| requests / static_requests / not_found | `goaccess_endpoint_{hits,visitors,bytes}` | `kind`, `endpoint`, `method`, `protocol` |
| hosts | `goaccess_host_{hits,visitors,bytes}` | `host` |
| os | `goaccess_os_{hits,visitors,bytes}` | `group`, `os` |
| browsers | `goaccess_browser_{hits,visitors,bytes}` | `group`, `browser` |
| visit_time | `goaccess_hour_{hits,visitors,bytes}` | `hour` (00-23) |
| referring_sites | `goaccess_referrer_{hits,visitors,bytes}` | `referrer` |
| status_codes | `goaccess_status_{hits,visitors,bytes}` | `group`, `code` |

Los tres paneles de endpoints (dynamic/static/404) se colapsan en `goaccess_endpoint_*` con label `kind` in `{dynamic, static, not_found}`.

---

## Queries de ejemplo

```promql
# Top 10 endpoints dinámicos por hits
topk(10, sum by (endpoint, method) (goaccess_endpoint_hits{kind="dynamic"}))

# Ratio de 4xx sobre el total
sum(goaccess_status_hits{group=~"4xx.*"}) / sum(goaccess_status_hits)

# Bandwidth total por servicio
sum by (service) (goaccess_bandwidth_bytes)

# Requests/segundo entrando al log (últimos 5 min)
deriv(sum(goaccess_requests_total)[5m:30s])

# Top 5 URLs con 404
topk(5, sum by (endpoint) (goaccess_endpoint_hits{kind="not_found"}))

# Distribución horaria (útil para picos)
sum by (hour) (goaccess_hour_hits)
```

---

## Troubleshooting

**El target en Prometheus está DOWN**
- Verifica que el puerto `9105` esté accesible desde el host de Prometheus (`curl http://<host>:9105/metrics`).
- Revisa firewall / security group.

**`/health` muestra `connected: false`**
- GoAccess no está corriendo o el puerto WS es distinto al configurado.
- `sudo ss -tlnp | grep 7890` en el host de GoAccess.
- Ajusta `websocket.url` en `/etc/goaccess-exporter/config.yaml` y `systemctl restart goaccess-exporter`.

**`/metrics` responde vacío (sin series `goaccess_*`)**
- El primer payload aún no ha llegado. Confirma con `curl /ready` → 200 significa que ya hubo al menos uno.
- Revisa `journalctl -u goaccess-exporter` en busca de errores de decode.

**Los dashboards muestran valores muy bajos comparados con GoAccess**
- GoAccess reporta el estado de la **ventana del log actual**, no el histórico total. Si rotas los logs, los contadores caen a lo que quede en el archivo activo. Es esperado.

**Cardinalidad muy alta**
- El exporter emite top-50 por panel (~1200 series típicas). Si el reporte de GoAccess crece por muchos endpoints únicos, considera reducir `--num-tests` o filtrar rutas dinámicas en el log-format.

---

## Licencia

Apache-2.0 license
