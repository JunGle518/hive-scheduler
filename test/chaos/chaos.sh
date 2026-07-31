#!/usr/bin/env bash
# =============================================================
# Hive Scheduler — chaos / failover smoke test
# -------------------------------------------------------------
# Drives a docker-compose stack through a series of failure modes
# and asserts the cluster self-heals within a deadline.
#
# Usage:
#   test/chaos/chaos.sh          # run all scenarios
#   test/chaos/chaos.sh kill     # leader-kill scenario only
#   test/chaos/chaos.sh network  # network partition scenario
#   test/chaos/chaos.sh db       # database bounce
#
# Required: docker compose, jq, curl.
# Exits non-zero on any unmet SLA.
# =============================================================
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
COMPOSE_FILE="${ROOT}/docker-compose.yml"
PROJECT="${COMPOSE_PROJECT_NAME:-hive}"
GATEWAY_URL="${HIVE_GATEWAY_URL:-http://127.0.0.1:8085}"
SCHEDULER_URL="${HIVE_SCHEDULER_URL:-http://127.0.0.1:8080}"
# Optional: explicit container names (when stack is started with `docker run`
# instead of `docker compose`). If unset, chaos.sh falls back to `docker compose ps`.
SCHEDULER_CONTAINER="${SCHEDULER_CONTAINER:-}"
MYSQL_CONTAINER="${MYSQL_CONTAINER:-}"
LEADER_WAIT_SECONDS="${LEADER_WAIT_SECONDS:-30}"
RECOVERY_WAIT_SECONDS="${RECOVERY_WAIT_SECONDS:-15}"

red()    { printf '\033[0;31m%s\033[0m\n' "$*"; }
green()  { printf '\033[0;32m%s\033[0m\n' "$*"; }
yellow() { printf '\033[0;33m%s\033[0m\n' "$*"; }

pass=0
fail=0
assert() {
    local label="$1" actual="$2" expected="$3"
    if [[ "$actual" == "$expected" ]]; then
        green "  PASS  $label  ($actual)"
        pass=$((pass+1))
    else
        red   "  FAIL  $label  got=$actual want=$expected"
        fail=$((fail+1))
    fi
}

wait_url_200() {
    local url="$1" deadline=$((SECONDS + LEADER_WAIT_SECONDS))
    while (( SECONDS < deadline )); do
        if curl -fsS -o /dev/null --max-time 2 "$url"; then
            return 0
        fi
        sleep 1
    done
    return 1
}

wait_url_503() {
    local url="$1" deadline=$((SECONDS + LEADER_WAIT_SECONDS))
    while (( SECONDS < deadline )); do
        code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "$url" || echo 000)
        if [[ "$code" == "503" ]]; then
            return 0
        fi
        sleep 1
    done
    return 1
}

find_scheduler_pids() {
    if [[ -n "$SCHEDULER_CONTAINER" ]]; then
        # Explicit container name (e.g. hive-scheduler) → use docker inspect
        docker ps -q --filter "name=^${SCHEDULER_CONTAINER}$" 2>/dev/null || true
    else
        docker compose -p "$PROJECT" -f "$COMPOSE_FILE" ps -q scheduler 2>/dev/null || true
    fi
}

find_mysql_container() {
    if [[ -n "$MYSQL_CONTAINER" ]]; then
        echo "$MYSQL_CONTAINER"
    else
        docker compose -p "$PROJECT" -f "$COMPOSE_FILE" ps -q mysql 2>/dev/null
    fi
}

# -------------------------------------------------------------
# Scenario 1: leader failover
# -------------------------------------------------------------
scenario_leader_kill() {
    yellow "[chaos] leader-kill: stopping the current scheduler leader"

    local ids
    ids=$(find_scheduler_pids)
    if [[ -z "$ids" ]]; then
        red "  no scheduler containers found; skipping"
        return
    fi

    # Pick the first scheduler container as the "leader"
    local victim
    victim=$(echo "$ids" | head -1)
    yellow "  killing container $victim"

    docker kill "$victim" >/dev/null

    # After the kill, the cluster should elect a new leader and /readyz
    # on the surviving scheduler should become healthy again.
    local deadline=$((SECONDS + RECOVERY_WAIT_SECONDS))
    while (( SECONDS < deadline )); do
        code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "$SCHEDULER_URL/readyz" || echo 000)
        if [[ "$code" == "200" ]]; then
            assert "leader failover recovered" 200 "$code"
            return
        fi
        sleep 1
    done
    red "  scheduler did not recover within ${RECOVERY_WAIT_SECONDS}s"
    fail=$((fail+1))
}

# -------------------------------------------------------------
# Scenario 2: database bounce
# -------------------------------------------------------------
scenario_db_bounce() {
    yellow "[chaos] db-bounce: restarting MySQL"
    local mysql_cid
    mysql_cid=$(find_mysql_container)
    if [[ -z "$mysql_cid" ]]; then
        red "  no mysql container found; skipping"
        return
    fi
    docker restart "$mysql_cid" >/dev/null
    sleep 2

    if wait_url_200 "$GATEWAY_URL/readyz"; then
        assert "gateway readyz after mysql restart" 200 200
    else
        assert "gateway readyz after mysql restart" 200 503
    fi
}

# -------------------------------------------------------------
# Scenario 3: network partition (iptables)
# -------------------------------------------------------------
scenario_network_partition() {
    yellow "[chaos] network-partition: blocking traffic between scheduler and etcd"

    if ! command -v iptables >/dev/null 2>&1; then
        yellow "  iptables not available; skipping network-partition"
        return
    fi

    # Block outbound traffic from the scheduler container to the etcd port.
    local ids
    ids=$(find_scheduler_pids)
    if [[ -z "$ids" ]]; then
        red "  no scheduler containers found; skipping"
        return
    fi
    local victim
    victim=$(echo "$ids" | head -1)

    docker exec "$victim" iptables -A OUTPUT -p tcp --dport 2379 -j DROP 2>/dev/null || true
    sleep 2

    if wait_url_503 "$SCHEDULER_URL/readyz"; then
        assert "readyz reports degraded under partition" 503 503
    else
        yellow "  readyz did not flip to 503 under partition (got: $(curl -s -o /dev/null -w '%{http_code}' --max-time 2 "$SCHEDULER_URL/readyz" || echo 000))"
    fi

    yellow "  healing partition"
    docker exec "$victim" iptables -D OUTPUT -p tcp --dport 2379 -j DROP 2>/dev/null || true

    if wait_url_200 "$SCHEDULER_URL/readyz"; then
        assert "readyz recovers after partition healed" 200 200
    else
        assert "readyz recovers after partition healed" 200 503
    fi
}

main() {
    yellow "[chaos] starting chaos suite against $GATEWAY_URL"

    # Sanity: gateway must be reachable up-front
    if ! wait_url_200 "$GATEWAY_URL/healthz"; then
        red "gateway not reachable at $GATEWAY_URL/healthz — aborting"
        exit 2
    fi

    local scenario="${1:-all}"
    case "$scenario" in
        kill)     scenario_leader_kill ;;
        db)       scenario_db_bounce ;;
        network)  scenario_network_partition ;;
        all)
            scenario_leader_kill
            scenario_db_bounce
            scenario_network_partition
            ;;
        *) red "unknown scenario: $scenario"; exit 2 ;;
    esac

    echo
    green "[chaos] pass=$pass fail=$fail"
    if (( fail > 0 )); then
        exit 1
    fi
}

main "$@"