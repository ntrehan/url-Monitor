# URL Health Monitor

A production-style URL health monitoring system. Periodically checks registered URLs, records status, latency, and failure data, and exposes Prometheus metrics. Inspired by Pingdom/UptimeRobot — built lean for real-world platform engineering practice.

---

## Why This Project

This covers a dense intersection of platform engineering skills that come up in senior interviews:

- **Go service design** — two small, focused binaries with clear responsibilities
- **Postgres as the source of truth** — schema design, migrations, query patterns
- **Prometheus metrics** — instrumenting a Go service correctly (not just adding a library)
- **Docker and container packaging** — multi-stage builds, image hygiene
- **Kubernetes deployment** — Deployments, Services, ConfigMaps, resource limits, health probes
- **Helm** — parameterized chart for the full stack
- **EKS + Terraform** — real cloud infrastructure, not just local clusters
- **Observability story** — metrics, dashboards, alerting rules — end to end

The system is simple enough to explain in 5 minutes, complex enough to drive a 90-minute deep-dive.

---

## High-Level Architecture

```
 Client (curl / script)
        │
        ▼
 ┌─────────────┐         ┌──────────────┐
 │  API Service │        │Worker Service│
 │  (HTTP REST) │        │ (check loop) │
 └──────┬──────┘         └──────┬───────┘
        │                       │
        └────────┬──────────────┘
                 │
         ┌───────▼────────┐
         │    Postgres     │
         │  (monitors,     │
         │  check_results) │
         └───────┬────────┘
                 │
     ┌───────────▼───────────┐
     │  Prometheus scrapes    │
     │  /metrics on each svc  │
     └───────────┬───────────┘
                 │
         ┌───────▼──────┐
         │    Grafana    │
         │  (dashboards) │
         └──────────────┘
```

Both the API and Worker are separate binaries that share the same Postgres database. No message queue. No shared memory. No RPC between them.

---

## Component Responsibilities

### API Service (`cmd/api`)
- Exposes REST endpoints for managing monitors
- Reads and writes the `monitors` table
- Reads `check_results` for reporting
- Exposes `/metrics` for Prometheus scraping
- Exposes `/healthz` for Kubernetes liveness/readiness probes
- No authentication in v1

### Worker Service (`cmd/worker`)
- Runs a loop on a configurable interval (default: 30s)
- Queries Postgres for all registered monitors
- Issues an HTTP GET to each URL sequentially with a configurable timeout
- Records status code, latency (ms), success flag, and any error string
- Exposes `/metrics` for Prometheus scraping
- Does not communicate with the API service directly

### Postgres
- Single source of truth for monitor config and check history
- `monitors` table — what to check and how often
- `check_results` table — historical record of every check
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
  → sleep until next interval
```

Concurrency is an explicit future improvement, not a v1 requirement.

### Observability Flow
```
Prometheus scrapes GET /metrics (API + Worker) every 15s
  → stores time-series data
Grafana queries Prometheus
  → renders dashboards
  → evaluates alert rules
```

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
- `limit` — number of results (default: 20, max: 100)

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

### `GET /healthz`
Kubernetes liveness/readiness probe.

**Response** `200 OK`
```json
{ "status": "ok" }
```

---

### `GET /metrics`
Prometheus scrape endpoint (exposed by both services). Worker exposes:

```
url_monitor_checks_total{status="success|failure"}   counter
url_monitor_check_duration_seconds                   histogram
url_monitor_active_monitors                          gauge
```

Note: metrics are not labeled by raw URL in v1. Per-URL label cardinality can grow unbounded as monitors are added — that tradeoff is deferred until there's a clear need.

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
  → sleep until next interval
```

No retry logic in v1. No concurrency in v1. One check per monitor, one result row. Both are deliberate starting points — easy to add later and worth discussing in interviews.

---

## Out of Scope (v1)

- Authentication / API keys
- Frontend UI
- Alerting / notifications (email, Slack, PagerDuty)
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

## Planned Phases

| Phase | Goal |
|-------|------|
| 0 | Repo scaffold, README contract (this phase) |
| 1 | Go implementation — API + Worker, local Postgres |
| 2 | Prometheus metrics, `/metrics` endpoint |
| 3 | Docker — multi-stage builds, docker-compose for local dev |
| 4 | Kubernetes — Deployments, Services, ConfigMaps, health probes |
| 5 | Prometheus + Grafana on Kubernetes — scrape config, dashboards |
| 6 | EKS + Terraform — cluster, managed Postgres, IAM, networking |
| 7 | Helm — chart wrapping the full stack |
| 8 (optional) | Kubernetes Operator / CRD for monitor resources |

---

## Interview Talking Points

### Control Plane vs Execution Plane
The API is the control plane — it manages configuration (what to monitor). The Worker is the execution plane — it does the actual work. This separation means you can scale them independently. Multiple Worker replicas would require coordination (e.g. consistent hashing or Postgres advisory locks) to avoid duplicate checks — that's a deliberate future scope decision, not an oversight.

### Kubernetes Networking Path
A request to the API follows: Ingress → Kubernetes Service (ClusterIP) → Pod. The Worker needs no Ingress — it pulls work from Postgres, so it only needs egress to Postgres and to the URLs it's checking. Prometheus reaches both services via their ClusterIP Services using the scrape config.

### Observability Story
Three layers: (1) structured logs from both services — JSON to stdout, collected by a log agent, (2) Prometheus metrics scraped from `/metrics` on each service, (3) Grafana dashboards and alert rules. The worker owns the most operationally significant metrics; the API owns request-level metrics. In a cloud deployment, log aggregation and managed Prometheus are options — specifics depend on the environment and are deferred to the relevant phase.

### Scaling Tradeoffs
The Worker is stateless in design but stateful in practice — if two replicas run the same check, you get duplicate rows. Solutions: shard monitors by ID mod N, use Postgres advisory locks, or accept duplicates and deduplicate at read time. The right answer depends on check volume and acceptable complexity. For v1: one replica.

### Terraform vs Helm
Terraform owns infrastructure — the cluster, managed database, IAM roles, networking. Helm owns the application layer — Deployments, Services, ConfigMaps, resource limits. The boundary is: if it exists before the app is deployed, it's Terraform. If it ships with the app release, it's Helm. Avoid letting either tool do the other's job.
