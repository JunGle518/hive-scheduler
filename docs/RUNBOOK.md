# 🐝 Hive Scheduler — On-Call Runbook

> **Audience:** engineers paged for Hive Scheduler production incidents.
> **Scope:** triage, mitigation, and verification steps for the most common
> failure modes.

---

## 🚨 Severity Levels

| Sev | Definition | Response Time |
|-----|------------|---------------|
| **P1** | Scheduler down; tasks not running | 15 min |
| **P2** | Degraded; some tasks delayed/failing | 1 h |
| **P3** | Minor; non-critical feature broken | 4 h |
| **P4** | Cosmetic / nice-to-have | next business day |

---

## 🔍 1. First Things to Check (60 seconds)

```bash
# 1. Are all processes alive?
curl -fsS http://gateway:8085/healthz
curl -fsS http://scheduler:8080/healthz
curl -fsS http://executor:8081/healthz

# 2. Are downstream dependencies reachable?
curl -fsS http://gateway:8085/readyz
curl -fsS http://scheduler:8080/readyz

# 3. Recent error rate
curl -s http://scheduler:8080/metrics | grep hive_error_total
```

If `/readyz` returns **503**, the JSON body lists which dependency failed:

```json
{"checks": {"mysql": "ping: dial tcp ...: i/o timeout"}}
```

---

## 🛑 2. Scheduler Won't Elect a Leader (P1)

**Symptoms:** no scheduler reports `leader: true`; tasks pile up in `PENDING`.

**Triage:**

```bash
# Is etcd healthy?
docker exec hive-etcd etcdctl endpoint health

# Are there stale leader entries?
docker exec hive-etcd etcdctl get /hive/scheduler/leader --prefix
```

**Common causes & fixes:**

1. **etcd quorum lost** — restart the dead etcd member, or restore from snapshot.
2. **Network partition** between scheduler pods → heal the partition;
   pods will re-elect within ~10s (session TTL).
3. **Clock skew** > 1s between etcd and scheduler → sync NTP, restart scheduler.

**Verify:**

```bash
# A new leader must appear within 30s
watch -n 1 'curl -s http://scheduler:8080/healthz | jq .leader'
```

---

## 🐢 3. Tasks Stuck in RUNNING

**Symptoms:** executions stay `RUNNING` for > expected duration.

```sql
SELECT id, task_id, started_at, TIMESTAMPDIFF(MINUTE, started_at, NOW()) AS age_min
FROM hive_execution_log
WHERE status = 'RUNNING'
ORDER BY started_at ASC;
```

**Triage:**

1. Check executor health: `curl http://executor:8081/readyz`
2. Check Redis stream depth:
   ```bash
   redis-cli XLEN hive:tasks:queue
   ```
3. If a specific executor is unhealthy, drain it:
   ```bash
   curl -X POST http://executor:8081/api/v1/executor/drain
   ```

---

## 💥 4. MySQL Down (P1)

**Symptoms:** `/readyz` returns 503 with `mysql: ...`; log volume spikes on connection errors.

**Mitigation:**

1. Check MySQL health: `docker exec hive-mysql mysqladmin ping`
2. If MySQL is alive but connections are exhausted:
   ```sql
   SHOW PROCESSLIST;
   SHOW STATUS LIKE 'Threads_connected';
   ```
   If `Threads_connected` ≥ `max_connections`, find long-running queries and kill them.
3. If MySQL host is down, restart it. The scheduler's WaitGroup-based retry
   logic will reconnect within 30s; `/readyz` will flip back to 200.

---

## 🔥 5. Redis Lost

**Symptoms:** task submission fails; `/readyz` reports `redis: i/o timeout`.

**Mitigation:**

1. `docker exec hive-redis redis-cli ping`
2. If Redis OOM: `redis-cli INFO memory`; raise `maxmemory` or evict keys.
3. If RDB persistence is corrupted: restart Redis from AOF, or restore snapshot.

---

## 🌐 6. Gateway Returns 5xx

**Triage:**

```bash
# Recent error log
docker logs hive-gateway --since 5m | grep -i 'error\|panic' | tail -30

# Active connections
curl -s http://gateway:8085/metrics | grep go_goroutines
```

If goroutine count is climbing unbounded, look for goroutine leaks in
the most recent deploy. Roll back via `docker compose up -d --force-recreate gateway`.

---

## 🧪 7. Leader Failover Drill (chaos)

```bash
# Verify failover within 30s
test/chaos/chaos.sh kill
```

Expected: surviving scheduler reports `leader: true` within 30 seconds.

---

## 📞 8. Escalation

1. **L1** — On-call engineer attempts mitigation per this runbook.
2. **L2** — If unmitigated in 30 min, page the platform team lead.
3. **L3** — If data loss is imminent, page the DBA on-call.

---

## 🔧 9. Useful One-Liners

```bash
# count of PENDING tasks
mysql -e "SELECT COUNT(*) FROM hive_task t JOIN hive_execution_log e ON t.id=e.task_id WHERE e.status='PENDING'"

# last 50 execution failures
mysql -e "SELECT id, task_id, error, finished_at FROM hive_execution_log WHERE status='FAILED' ORDER BY finished_at DESC LIMIT 50"

# etcd leader key
docker exec hive-etcd etcdctl get /hive/scheduler/leader --print-value-only
```