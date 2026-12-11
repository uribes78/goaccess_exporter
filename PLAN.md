# Security Improvement Plan

This document tracks security hardening work for `goaccess_exporter` (GoAccess WebSocket -> Prometheus exporter).

## Status legend

- `[ ]` pending
- `[~]` in progress
- `[x]` done
- `[!]` blocked / needs decision

## Context / threat model

The exporter is an internal observability service:
- Outbound: connects to a GoAccess WebSocket (`ws://`/`wss://`) and reads JSON snapshots.
- Inbound: exposes HTTP endpoints (`/metrics`, `/health`, `/ready`) for Prometheus/orchestrators.
- No end-user UI, sessions, cookies, or database.

Main risks: exposed HTTP surface, weak/optional auth, plaintext transport for remote deployments, unbounded metric-label cardinality from upstream payloads, dependency/supply-chain hygiene.

---

## Phase 1 - HTTP hardening & input validation (start here)

**Goal:** reduce immediate exposure and DoS/auth weaknesses with low-risk code changes.

- [x] Add HTTP server timeouts and limits (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, `MaxHeaderBytes`).
- [x] Harden `/metrics` API-key auth:
  - [x] constant-time key comparison
  - [x] support `X-API-Key` and `Authorization: Bearer <token>`
  - [x] keep `api_key` query param for backward compatibility, but log deprecation warning when used
- [x] Validate `websocket.url` scheme/host (`ws` or `wss`, host required).
- [x] Add HTTP endpoint tests (health/ready/auth behavior).
- [x] Add config validation test for invalid WebSocket scheme.
- [x] Update README security notes (prefer header auth, avoid query-param secrets, bind/firewall guidance).
- [x] Run `go test ./...`.

**Notes / follow-ups:**
- Query-param API key remains supported for compatibility; remove in a future major/configurable phase.
- Default listen remains `:9105` for compatibility; Phase 2 evaluates safer default.

---

## Phase 2 - Secure defaults & secret handling

**Goal:** make secure deployment the default.

- [x] Change default listen from `:9105` to `127.0.0.1:9105` (document migration impact).
- [x] Fail startup on non-loopback listen without API key unless `auth.allow_insecure_no_auth=true` is explicitly set.
- [x] Add optional API key source from environment variable/file (`auth.api_key_env`, `auth.api_key_file`) with precedence over inline/legacy key.
- [x] Add Unix config/secret file permission warnings (group/world-readable).
- [x] Document TLS/reverse-proxy patterns (mTLS/basic auth / Prometheus authorization) for remote Prometheus scraping.
- [x] Document `wss://` usage for non-local GoAccess endpoints.

**Notes / follow-ups:**
- `api_key` (legacy) and inline `auth.api_key` are still accepted for compatibility but discouraged.
- Default bind is now loopback-only; remote scraping requires explicit bind + auth/TLS/network controls.

---

## Phase 3 - Payload/cardinality & DoS protections

**Goal:** treat upstream GoAccess payload as untrusted input.

- [x] Cap emitted rows per panel (defensive limit, even if GoAccess already top-N).
- [x] Cap label value lengths (`endpoint`, `referrer`, `host`, `method`, `protocol`, etc.).
- [x] Normalize/drop pathological label values and count drops.
- [x] Add limits/guards for oversized/unexpected payload structures (configurable limits + truncation).
- [x] Add max series emitted per scrape and graceful degradation.

**Notes / follow-ups:**
- Label truncation appends a short hash to reduce collisions when many values share long prefixes.
- Collector exposes internal stats (`EmittedSeries/DroppedRows/DroppedSeries`) for future self-metrics (Phase 5).

---

## Phase 4 - Dependencies & supply chain

**Goal:** keep build/runtime dependencies current and verifiable.

- [x] Run `go mod tidy` and keep module metadata clean.
- [x] Run `govulncheck ./...` (added to CI).
- [x] Migrate `nhooyr.io/websocket` (archived) to `github.com/coder/websocket`.
- [x] Confirm `go` directive/toolchain is a supported released version and align CI (CI uses `go-version-file: go.mod`).
- [x] Ensure no committed build artifact in git (`bin/` ignored; no tracked binary found). Release checksums/signing remain an operational follow-up.
- [x] Add dependency update automation (Dependabot for gomod + GitHub Actions).

**Notes / follow-ups:**
- `govulncheck ./...` reported no vulnerabilities affecting this code.
- Add release workflow with checksums/signatures/provenance when publishing binaries.

---

## Phase 5 - Observability, tests, and operations

**Goal:** make security-relevant failures visible and test-covered.

- [x] Add exporter self-metrics:
  - [x] websocket connect/reconnect/error counters
  - [x] payload decode errors
  - [x] unauthorized `/metrics` requests
  - [x] last payload size/timestamp/series count
- [x] Add tests for websocket runner reconnect/backoff behavior.
- [x] Add tests for cache concurrency/snapshot behavior.
- [x] Add deployment security checklist (firewall, bind address, auth/TLS, secret handling, least privilege).
- [x] Add CI checks: `go test ./...`, `go vet ./...`, `govulncheck`, static analysis (`staticcheck`).

**Notes / follow-ups:**
- Self-metrics are exposed as `goaccess_exporter_*` gauges/counters (e.g. WS reconnects, decode errors, unauthorized requests, payload size/timestamp, last scrape emitted/dropped series).

---

## Quick wins backlog (not phased yet)

- [ ] Ensure `/health` does not expose unnecessary details in public deployments (or document as internal-only).
- [ ] Consider separate liveness/readiness semantics for orchestrators.
- [ ] Add `prometheus` scrape config examples with `authorization` / basic auth / TLS.
- [ ] Add Makefile/task for common checks (`test`, `vet`, `vulncheck`, `build`).
