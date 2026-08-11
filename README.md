# URL Health Monitor

A production-style URL health monitoring system. Periodically checks registered URLs, records status, latency, and failure data, and exposes Prometheus metrics. Inspired by Pingdom/UptimeRobot — built lean for real-world platform engineering practice.

**Contents:** [Status](#status) · [Why This Project](#why-this-project) · [Running It Locally](#running-it-locally) · [Architecture](#high-level-architecture) · [Component Responsibilities](#component-responsibilities) · [Data Flow](#data-flow) · [Authentication](#authentication) · [UI](#ui) · [Alerting](#alerting) · [API Contract](#v1-api-contract) · [Database Schema](#database-schema) · [Worker Loop](#worker-loop-behavior) · [Out of Scope](#out-of-scope-v1) · [Scaling to Production](#scaling-to-production) · [Roadmap](#roadmap)

---

## Status

**Built today:** the two Go services, Postgres schema, Prometheus metrics, a minimal API-key auth gate, threshold-based alert rules with live evaluation, a React dashboard UI, and a full local stack via Docker Compose (API, worker, Postgres, Prometheus, Grafana with pre-provisioned dashboards).

**Not built yet:** Kubernetes manifests, a Helm chart, Terraform/EKS infrastructure, and outbound alert notifications (email/Slack/PagerDuty — today's alerts are visible in the UI only). These are roadmap items, not part of the current repo — see [Roadmap](#roadmap) below.

---

## Why This Project

This targets a dense intersection of platform engineering skills that come up in senior interviews. Implemented so far:

- **Go service design** — two small, focused binaries with clear responsibilities
- **Postgres as the source of truth** — schema design, query patterns
- **Prometheus metrics** — instrumenting a Go service correctly (not just adding a library)
- **Docker and container packaging** — multi-stage builds (including a Node build stage for the frontend), image hygiene
- **Observability story** — metrics, dashboards, and threshold-based alert evaluation end to end (outbound notification delivery not yet built)
- **Frontend on top of a Go API** — a React + TypeScript dashboard (Chart.js) served by the API binary itself

Planned, not yet built (see [Roadmap](#roadmap)):

- **Kubernetes deployment** — Deployments, Services, ConfigMaps, resource limits, health probes
- **Helm** — parameterized chart for the full stack
- **EKS + Terraform** — real cloud infrastructure, not just local clusters

The system is simple enough to explain in 5 minutes, complex enough to drive a 90-minute deep-dive.

---

## Running It Locally

**Docker Compose (recommended)** — builds the React app and both Go binaries automatically:
```bash
docker compose up --build
./scripts/seed.sh          # registers 3 demo monitors
```
Then open `http://localhost:8080/ui/` — no login, the dashboard already has its API key baked in at build time (see [Authentication](#authentication)).

**Bare `go build` (without Docker)** — the API binary embeds the React build output via `go:embed`, so that output must exist first:
```bash
cd web && npm install && npm run build && cd ..
go build ./...
```
Frontend-only iteration is faster via Vite's dev server, proxied to a locally running API. It picks up `web/.env.development` (`VITE_API_KEY=dev-local-key`) automatically:
```bash
cd web && npm run dev   # http://localhost:5173, proxies /monitors,/alerts,/healthz to :8080
```

---

## High-Level Architecture

```
 Browser (React dashboard, /ui/)   curl / script
        │                               │
        ▼                               ▼
 ┌─────────────┐         ┌──────────────┐
 │  API Service │        │Worker Service│
 │  (HTTP REST, │        │ (check loop, │
 │   serves UI) │        │ alert eval)  │
 └──────┬──────┘         └──────┬───────┘
        │                       │
        └────────┬──────────────┘
                 │
         ┌────────▼─────────┐
         │     Postgres      │
         │ (monitors,        │
         │  check_results,   │
         │  alert_rules)     │
         └────────┬─────────┘
                 │
     ┌───────────▼───────────┐
     │  Prometheus scrapes   │
     │  /metrics on each svc │
     └───────────┬───────────┘
                 │
         ┌───────▼──────┐
         │    Grafana   │
         │  (dashboards)│
         └──────────────┘
```

Both the API and Worker are separate binaries that share the same Postgres database. No message queue. No shared memory. No RPC between them.

---

## Component Responsibilities

### API Service (`cmd/api`)
- Exposes REST endpoints for managing monitors and alert rules
- Reads and writes the `monitors` and `alert_rules` tables
- Reads `check_results` for reporting
- Exposes `/metrics` for Prometheus scraping
- Exposes `/healthz` for Kubernetes liveness/readiness probes
- Exposes `/ui/` — the React dashboard (embedded into the binary, see [UI](#ui))
- Gated by a single shared API key (see [Authentication](#authentication)) — a demo-grade gate, not a full auth system

### Worker Service (`cmd/worker`)
- Runs a loop on a configurable interval (default: 30s)
- Queries Postgres for all registered monitors
- Issues an HTTP GET to each URL sequentially with a configurable timeout
- Records status code, latency (ms), success flag, and any error string
- Evaluates each monitor's alert rules against the just-recorded check and updates firing state (see [Alerting](#alerting))
- Exposes `/metrics` for Prometheus scraping
- Does not communicate with the API service directly

### Postgres
- Single source of truth for monitor config, check history, and alert rules
- `monitors` table — what to check and how often
- `check_results` table — historical record of every check
- `alert_rules` table — per-monitor threshold rules and their current firing state
- Migrations managed via SQL files (no ORM)

### Prometheus
- Scrapes `/metrics` from both the API service and the Worker service
- Worker metrics are the most operationally significant (check counts, latency, failures)
- API metrics cover request rates and endpoint health

### Grafana
- Connected to Prometheus as a datasource
- Dashboards for: check success rate, p50/p95/p99 latency, failure trends

---

## Data Flow

### Monitor Registration Flow
```
POST /monitors
  → validate request body
  → insert row into monitors table
  → return created monitor with ID
```

### Worker Check Flow
```
every 30s (configurable):
  → SELECT id, url, interval_seconds FROM monitors
  → for each monitor (sequentially):
      → HTTP GET url with timeout
      → record latency, status_code, success, error_message
      → INSERT INTO check_results
      → update Prometheus counters
      → evaluate this monitor's alert_rules against the new result
      → update each rule's is_firing / triggered_at
  → sleep until next interval
```

Concurrency is an explicit future improvement, not a v1 requirement.

### Observability Flow
```
Prometheus scrapes GET /metrics (API + Worker) every 15s
  → stores time-series data
Grafana queries Prometheus
  → renders dashboards
```

The React dashboard polls the API directly (every 10s) for monitors, results, and alert state — it does not go through Prometheus/Grafana.

---

## Authentication

The API is gated by a single shared API key, not user accounts. If `API_KEY` is set, every `/monitors*` and `/alerts*` route requires an `X-API-Key` header matching it, or the request gets `401 Unauthorized`. If `API_KEY` is unset, auth is skipped entirely (the local dev/Compose default is `dev-local-key`). `/healthz`, `/metrics`, and `/ui/*` are never gated — probes, scraping, and the login-less dashboard shell all need to load unauthenticated.

There's no per-key scoping, rotation, or expiry — it's a gate, not an auth system. There's also no runtime key entry: the dashboard has no login UI. `VITE_API_KEY` is baked into the JS bundle at build time (`web/.env.development` for `npm run dev`; the `VITE_API_KEY` build arg in [Dockerfile.api](Dockerfile.api) for the Docker build, wired from `docker-compose.yml`) and must be kept in sync with the API's `API_KEY` value by hand — anyone who can read the bundle can read the key, same as any client-side "secret."

---

## UI

`GET /ui/` serves a React + TypeScript single-page app (source in [web/](web/), built with Vite, charts via Chart.js/react-chartjs-2). The production build is embedded into the API binary via `go:embed` (`cmd/api/webdist`, generated by `npm run build` — see [Running It Locally](#running-it-locally)), so the whole stack is still one deployable Go binary per service, same philosophy as the rest of the project.

The dashboard covers all three UI features built so far:
- **Register monitors** — add a URL + check interval
- **Per-monitor dashboard** — uptime %, average/p50/p95/p99 latency, a Chart.js latency line chart, and a health strip (green/red per check), all over a selectable timeframe (last 50 checks, 15m, 1h, 6h, or 24h)
- **Alert rules** — create/delete threshold rules per monitor and see live firing state (see [Alerting](#alerting))

It's a demo dashboard, not a production-grade frontend — no routing, no state management library, no design system.

---

## Alerting

Alert rules are per-monitor thresholds, created and viewed from the UI or API. Two rule types exist:

- `latency_above_ms` — fires if the most recent check's latency exceeds the threshold; `last_value` is that latency
- `consecutive_failures` — fires if the last N checks (N = threshold) all failed; `last_value` is the current consecutive-failure streak (capped at 500 checks back)

The **worker** evaluates every rule for a monitor immediately after recording that monitor's check result, and persists `is_firing` / `last_value` / `triggered_at` on the `alert_rules` row — `last_value` updates on every evaluation, not just while firing, so it also shows the current reading on a healthy rule. The UI polls `GET /alerts` and shows a clickable "N alerts firing" banner; expanding it lists each firing alert's monitor, the offending value vs. threshold (e.g. "Latency 620ms (threshold 500ms)"), and when it started firing. The same detail line appears next to each rule in the per-monitor alerts panel.

**What's not built:** outbound notifications. There's no email/Slack/PagerDuty delivery — firing state is visible only in the UI/API, not pushed anywhere. That's the next logical step (see [Roadmap](#roadmap)).

---

## v1 API Contract

### `POST /monitors`
Register a URL to be monitored.

**Request**
```json
{
  "url": "https://example.com",
  "interval_seconds": 30
}
```

**Response** `201 Created`
```json
{
  "id": 1,
  "url": "https://example.com",
  "interval_seconds": 30,
  "created_at": "2024-01-01T00:00:00Z"
}
```

---

### `GET /monitors`
List all registered monitors.

**Response** `200 OK`
```json
[
  {
    "id": 1,
    "url": "https://example.com",
    "interval_seconds": 30,
    "created_at": "2024-01-01T00:00:00Z"
  }
]
```

---

### `GET /monitors/{id}/results`
Get recent check results for a monitor.

**Query params**
- `limit` — number of results (default: 20, max: 2000)
- `since` — a Go duration string (e.g. `15m`, `1h`, `24h`); if set, only results within that window are returned, most recent first, still capped by `limit`

**Response** `200 OK`
```json
[
  {
    "id": 1,
    "monitor_id": 1,
    "checked_at": "2024-01-01T00:00:00Z",
    "status_code": 200,
    "latency_ms": 142,
    "success": true,
    "error_message": ""
  }
]
```

---

### `POST /monitors/{id}/alerts`
Create an alert rule for a monitor.

**Request**
```json
{
  "type": "latency_above_ms",
  "threshold": 500
}
```
`type` is `latency_above_ms` or `consecutive_failures`. `threshold` must be > 0.

**Response** `201 Created`
```json
{
  "id": 1,
  "monitor_id": 1,
  "type": "latency_above_ms",
  "threshold": 500,
  "is_firing": false,
  "last_value": null,
  "triggered_at": null,
  "last_checked_at": null,
  "created_at": "2024-01-01T00:00:00Z"
}
```

---

### `GET /monitors/{id}/alerts`
List alert rules for one monitor.

---

### `GET /alerts`
List every alert rule across all monitors (each row includes `monitor_url`), ordered firing-first. Used by the dashboard's global "N alerts firing" banner.

---

### `DELETE /alerts/{id}`
Delete an alert rule. `204 No Content` on success, `404` if it doesn't exist.

---

### `GET /healthz`
Kubernetes liveness/readiness probe.

**Response** `200 OK`
```json
{ "status": "ok" }
```

---

### `GET /metrics`
Prometheus scrape endpoint, exposed by both services on their own ports (API on `:8080`, Worker on `:9091` — see [prometheus.yml](prometheus.yml)).

**Worker** (`cmd/worker/checker.go`):
```
url_monitor_worker_checks_total            counter    total checks performed
url_monitor_worker_checks_failed_total     counter    checks where success = false
url_monitor_worker_check_duration_seconds  histogram  per-check HTTP latency, buckets 0.05s–10s
```

**API** (`cmd/api/metrics.go`), recorded by the `instrument()` middleware on every `/monitors*` and `/alerts*` route:
```
url_monitor_api_requests_total{method,route,status}      counter    request count by low-cardinality route pattern
url_monitor_api_request_duration_seconds{method,route}    histogram  request latency
```

`route` is the path *pattern* (e.g. `/monitors/{id}/results`), never the raw path or URL — see the cardinality note below. These are exactly the series the Grafana dashboards in [grafana/provisioning/dashboards/](grafana/provisioning/dashboards/) query (e.g. `histogram_quantile(0.95, rate(url_monitor_worker_check_duration_seconds_bucket[5m]))` for worker p95 latency).

Note: metrics are not labeled by raw monitored URL in v1. Per-URL label cardinality can grow unbounded as monitors are added — that tradeoff is deferred until there's a clear need (see [Scaling to Production](#scaling-to-production)).

---

## Database Schema

### `monitors`
```sql
CREATE TABLE monitors (
    id               BIGSERIAL PRIMARY KEY,
    url              TEXT NOT NULL,
    interval_seconds INT  NOT NULL DEFAULT 30,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### `check_results`
```sql
CREATE TABLE check_results (
    id            BIGSERIAL PRIMARY KEY,
    monitor_id    BIGINT NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    checked_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    status_code   INT,
    latency_ms    INT NOT NULL,
    success       BOOLEAN NOT NULL,
    error_message TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_check_results_monitor_id ON check_results(monitor_id);
CREATE INDEX idx_check_results_checked_at ON check_results(checked_at DESC);
```

### `alert_rules`
```sql
CREATE TABLE alert_rules (
    id              BIGSERIAL PRIMARY KEY,
    monitor_id      BIGINT NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    type            TEXT NOT NULL CHECK (type IN ('latency_above_ms', 'consecutive_failures')),
    threshold       INT NOT NULL CHECK (threshold > 0),
    is_firing       BOOLEAN NOT NULL DEFAULT false,
    last_value      INT,
    triggered_at    TIMESTAMPTZ,
    last_checked_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_alert_rules_monitor_id ON alert_rules(monitor_id);
```

No UUIDs. No soft deletes. No versioning. Keep it flat.

---

## Worker Loop Behavior

```
startup:
  → load config (DB DSN, check interval, HTTP timeout)
  → open Postgres connection pool
  → enter main loop

every interval:
  → SELECT id, url, interval_seconds FROM monitors
  → for each monitor (sequential):
      → HTTP GET with timeout (default: 10s)
      → measure latency
      → INSERT into check_results
      → increment Prometheus counters
      → evaluate alert_rules for this monitor, update firing state
  → sleep until next interval
```

No retry logic in v1. No concurrency in v1. One check per monitor, one result row. Both are deliberate starting points — easy to add later and worth discussing in interviews.

---

## Out of Scope (v1)

- User accounts, OAuth, or per-key scoping/rotation (only a single shared API key exists — see [Authentication](#authentication))
- Outbound alert notifications — email, Slack, PagerDuty (rules and firing state exist and are visible in the UI — see [Alerting](#alerting) — but nothing is pushed anywhere)
- Per-monitor timeout configuration
- Retry logic
- Pause/resume monitors (`active` flag is not in the schema)
- Concurrent check fan-out
- Per-URL Prometheus labels
- Multi-region checks
- Custom HTTP method, headers, or body assertions
- Rate limiting
- Kafka, Redis, SQS, or any message queue
- Custom Kubernetes operators or CRDs
- RBAC or multi-tenancy

---

## Scaling to Production

This repo runs one Postgres, one Prometheus, and one instance of each Go service — enough to demo end to end, not enough to run for real. None of what follows is built; it's the honest answer to "how would this actually scale," which matters more for this project's purpose (interview depth) than building it out would.

### Postgres: the data volume problem

`check_results` grows by one row per monitor per check interval, forever, with no retention. At 30s intervals, 1,000 monitors write ~2.9M rows/day — around 1B rows/year. The current schema (flat table, two indexes) has no answer for that beyond "let the disk fill up."

In rough order of effort:
1. **Retention** — periodically delete (or archive to cold storage) rows past a cutoff. Nothing here does this today; it'd be a scheduled job, not a feature of the app itself.
2. **Time-based partitioning** — partition `check_results` by `checked_at` (native Postgres declarative partitioning, e.g. monthly). Keeps indexes small and turns "drop old data" into an O(1) `DROP PARTITION` instead of a slow, bloat-inducing `DELETE`.
3. **Downsampling / rollups** — once raw rows age past the window the dashboard actually needs (e.g. 24h), compress them into hourly/daily aggregates (avg/p95 latency, success rate) and drop the raw rows. This is what TimescaleDB's continuous aggregates automate — adopting the TimescaleDB extension gets partitioning and rollups without hand-rolling both.
4. **Read/write separation** — right now the worker's write path (`INSERT` every interval) and the API's read path (dashboard queries) share one primary. In production: a read replica serves the API's reads, the worker writes only to the primary.
5. **Connection pooling** — each service's `database/sql` pool talks to Postgres directly; at N replicas that's N pools. Front the database with PgBouncer (or a managed pooler like RDS Proxy) so replica count doesn't multiply connection count.
6. **Sharding** — only relevant beyond this project's scale (many orgs/tenants); shard by `monitor_id` or a tenant key once a single (replicated, pooled, partitioned) primary genuinely can't keep up.

### Prometheus: the same problem, different shape

Local Prometheus keeps data on local disk with a retention window (default 15d) — fine for one instance scraping two targets, not for a fleet of services or months of history.

1. **Remote-write to long-term storage** — Thanos, Cortex, Grafana Mimir, or a managed target (Amazon Managed Prometheus, Grafana Cloud) for durable, queryable history beyond local retention, and deduplication across HA pairs (see below).
2. **Recording rules** — pre-compute the `histogram_quantile` queries the Grafana dashboards already run live (see [`GET /metrics`](#v1-api-contract)), so dashboards and any future alerting rules aren't recomputing over raw histogram buckets on every query.
3. **Cardinality discipline** — the app already avoids per-URL Prometheus labels for exactly this reason: thousands of monitored URLs as label values would blow up Prometheus's series count. Keep aggregating by route/status/type, never by a raw user-supplied identifier.
4. **Federation/sharding** — once one Prometheus can't scrape everything inside its interval, split scrape targets across multiple instances and query them together through Thanos/Mimir.

### High Availability

**API service** is the easy one — already stateless (all state lives in Postgres), so it's N replicas behind a load balancer / Kubernetes Service, rolling deploys via the existing `/healthz` probe, no session affinity needed. The API key would move from a build-time constant to a real secret (Kubernetes Secret, Vault, etc.) shared across replicas instead of baked into each build.

**Worker service is the real gap.** It's a single process running one sequential loop today; naively running multiple replicas would have every replica check every monitor — multiplying load on target URLs and writing duplicate rows. Two honest options:
- **Partition monitors across replicas** (e.g. `monitor_id % replica_count`, each worker only checks its shard) — simple, but rebalancing on scale-up/down needs coordination or tolerated churn.
- **Move to a work-queue model** — a scheduler enqueues "check this monitor now" jobs (SQS, Redis Streams, or even Postgres via `SELECT ... FOR UPDATE SKIP LOCKED`) and a pool of stateless workers consume from it. This gets horizontal scaling *and* failover for free — a dead worker's in-flight job just gets picked up by another — at the cost of introducing a queue, which this project deliberately doesn't have (see [Out of Scope](#out-of-scope-v1)).

Short of either, a single active worker with a hot standby via leader election (Postgres advisory locks or a Kubernetes lease) is the minimum viable HA step: no throughput scaling, but no single point of failure either.

**Postgres HA** — managed Postgres (RDS/Cloud SQL) with Multi-AZ synchronous replication and automatic failover is the pragmatic default. Self-managed means streaming replication plus Patroni + etcd/Consul for failover orchestration — meaningfully more operational surface than this project takes on.

**Prometheus HA** — Prometheus has no built-in clustering. The standard pattern is two identical instances scraping the same targets independently, deduplicated at query time by Thanos Query (or delegate this entirely to a managed remote-write target, which handles HA internally).

**Grafana** — stateless once its dashboards/config live in Postgres/MySQL instead of local SQLite (a datasource config change, not a code change); then it's N replicas behind a load balancer, same as the API.

All of this is the natural continuation of the Kubernetes/Helm/Terraform work already called out in the [Roadmap](#roadmap) below — this section is the "why" those layers would matter, not new scope on top of them.

---

## Roadmap

Not yet in this repo — the design intent below documents where these are headed, not what exists today:

- **Kubernetes manifests** — Deployments, Services, ConfigMaps, resource limits, health probes for the API and worker
- **Helm chart** — parameterized packaging of the above for the full stack
- **Terraform + EKS** — real cloud infrastructure (cluster, managed database, IAM roles, networking)
- **Outbound alert notifications** — deliver firing alerts to email/Slack/PagerDuty instead of only surfacing them in the UI

### Terraform vs Helm (intended boundary)
Terraform owns infrastructure — the cluster, managed database, IAM roles, networking. Helm owns the application layer — Deployments, Services, ConfigMaps, resource limits. The boundary is: if it exists before the app is deployed, it's Terraform. If it ships with the app release, it's Helm. Avoid letting either tool do the other's job.
