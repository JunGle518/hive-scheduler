# v0.1.1 — Patch Release (2026-08-03)

This is a **patch** release consolidating the 16 follow-up commits landed
between v0.1.0 (2026-07-12) and today. No breaking changes; safe to
upgrade in place.

## Highlights

### 🩺 Observability
- `/healthz` and `/readyz` on scheduler, executor, gateway — with parallel
  dependency probing (etcd / mysql / redis) and graceful drain via
  `MarkReady` / `MarkNotReady`.
- `pkg/health` shared module; `/health` kept as alias for back-compat.
- OpenAPI 3.0 spec embedded in the gateway binary, served at
  `/openapi.json` and `/docs`.
- All services expose the build version via `-ldflags` on `/healthz`.

### 🔐 Reliability
- `Server.Stop()` is now idempotent (`sync.Once`) — safe under crash loops.
- Graceful shutdown flips `MarkNotReady` **before** stopping the engine,
  so K8s stops routing traffic first.
- `internal/executor/executors/shell.go` — race-free process kill via
  `cmd.Start()` + `sync.WaitGroup`. Fixes the `TestShellExecutor_Timeout`
  flake under `-race`.
- `internal/admin/rbac_config.go` — `sync.Once` error cache replaced with
  `sync.RWMutex`; concurrent reads are race-clean and missing-config
  reads no longer poison the cache.
- `admin` `CreateTask` now persists `namespace_id` and `created_by` from
  the JWT caller; tolerates JSON-string forms from the legacy client.

### 🧪 Testing
- `internal/admin/rbac_full_test.go` — 1700+ lines of RBAC / middleware
  tests; `internal/admin` coverage raised 6.7% → 22.4%.
- `internal/scheduler/server_test.go` — Uptime / Stop-idempotency.
- `pkg/health`, `pkg/migrate`, `pkg/openapi` — dedicated unit tests.
- `test/e2e` package — skip-if-unavailable smoke tests against a running
  gateway.
- `test/chaos/chaos.sh` — leader-kill, db-bounce, network-partition
  scenarios with SLA assertions; hardened for `docker run` invocations.
- `scripts/check-coverage.sh` — CI coverage gate (default 20%, target
  30%).

### 🛠️ Tooling
- `pkg/migrate` — dependency-free SQL migration runner with `up` /
  `down` / `status`, dirty-state detection, SQLite + MySQL DDL.
- `cmd/migrate` standalone CLI for migration ops from CI.
- `scripts/perf/` — isolated perf stack (compose + harness).

### 📚 Docs
- `docs/RUNBOOK.md` — on-call runbook covering 9 incident scenarios.
- `README.md` — GitHub badges, feature table, English section.

## Security Notes

`/healthz`, `/readyz`, `/openapi.json`, `/docs` are intentionally
unauthenticated (K8s probes + public API docs). All other endpoints
require a valid JWT — unchanged from v0.1.0.

## Upgrade

In-place upgrade is supported:

```bash
docker compose pull
docker compose up -d
./scripts/migrate.sh up   # if you want to manage schema via the new runner
```

No DB migrations are **required** in this release; the runner only
tracks schema if you opt in. Existing services continue to bootstrap
their own schema on first start.

## What's Next

- v0.2 will tackle cross-region scheduling and the web console parity
  pass.
- Tracking issues: see the GitHub milestone.

---

Full diff: https://github.com/hive-scheduler/hive-scheduler/compare/v0.1.0...v0.1.1
