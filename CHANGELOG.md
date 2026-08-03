# Changelog

All notable changes to Hive Scheduler are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] — 2026-08-03

### Added
- `GET /healthz` and `GET /readyz` endpoints on all four services, with
  dependency probing (etcd / mysql / redis). `/health` kept as alias.
- `pkg/health` shared module with parallel dep checks, `MarkReady` /
  `MarkNotReady` for graceful drain.
- OpenAPI 3.0 spec at `api/openapi.json`, embedded into the gateway
  binary, served at `GET /openapi.json` and `GET /docs`.
- `pkg/migrate` — dependency-free SQL migration runner with up / down /
  status, dirty-state detection, SQLite + MySQL compatible DDL.
- `cmd/migrate` standalone CLI for migration operations from CI.
- `test/e2e` package with skip-if-unavailable smoke tests against a
  running gateway.
- `test/chaos/chaos.sh` — leader-kill, db-bounce, network-partition
  scenarios with SLA assertions.
- `scripts/check-coverage.sh` — CI coverage gate (default 20%, target
  30%).
- `internal/admin/rbac_full_test.go` — RBAC permission / middleware
  tests, raises `internal/admin` coverage from 6.7% → 22.4%.
- `internal/scheduler/server_test.go` — Uptime / Stop-idempotency tests;
  `Server.Stop()` is now safe to call multiple times via `sync.Once`.
- `pkg/health/health_test.go` — unit tests for the new health handler.
- `pkg/migrate/migrate_test.go` — SQLite-backed migration tests.
- `pkg/openapi/openapi_test.go` — spec validation + handler tests.
- `docs/RUNBOOK.md` — on-call runbook covering 9 incident scenarios.

### Changed
- `internal/executor/executors/shell.go` — race-free `cmd.Process.Kill`
  via `cmd.Start()` + `sync.WaitGroup`. **Fixes** the
  `TestShellExecutor_Timeout` race that failed under `-race`.
- `cmd/scheduler/main.go` — graceful shutdown now flips `MarkNotReady`
  before stopping the scheduler, so K8s stops routing traffic first.
- `cmd/executor/main.go` — same drain-before-stop pattern.
- `internal/admin/rbac_config.go` — replaced `sync.Once` error cache
  with `sync.RWMutex` to avoid poisoning the cache when rbac.yaml is
  missing; concurrent reads now race-clean.
- All HTTP services expose the binary version via `-ldflags '-X
  main.version=…'`; reported on `/healthz` and `/readyz`.

### Security
- All `GET /healthz`, `/readyz`, `/openapi.json`, `/docs` are unauthenticated
  (intentional, for K8s probes and public API docs). All other
  endpoints require a valid JWT.

## [0.1.0] — 2026-07-12

### Added
- Initial release: scheduler, executor, gateway, monitor services.
- MySQL / Etcd / Redis stack via docker-compose.
- Cron parsing, DAG scheduling, sharding, RBAC.
- Prometheus metrics + Grafana dashboards + alert rules.
- K8s manifests in `deploy/k8s`.

[Unreleased]: https://github.com/hive-scheduler/hive-scheduler/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/hive-scheduler/hive-scheduler/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/hive-scheduler/hive-scheduler/releases/tag/v0.1.0