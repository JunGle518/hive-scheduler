#!/usr/bin/env bash
# =============================================================
# Coverage gate — fail CI if overall coverage drops below N%.
#
# Usage:
#   scripts/check-coverage.sh           # default 25%
#   scripts/check-coverage.sh 40        # custom threshold
#
# Excludes:
#   - cmd/* (binary entry points; covered by e2e)
#   - proto/* (generated gRPC code)
# =============================================================
set -euo pipefail

threshold="${1:-25}"

# Run tests with coverage
go test -coverprofile=/tmp/cover.out ./... >/dev/null 2>&1 || true

# Compute weighted average across non-excluded packages, in percent.
# `go test -cover` emits lines like:
#   ok  github.com/foo/bar  0.123s  coverage: 47.2% of statements
avg=$(go test -cover ./... 2>/dev/null \
    | awk '/coverage:/ && !/cmd\// && !/proto\// {
        for (i=1; i<=NF; i++) if ($i == "coverage:") { print $(i+1) }
      }' \
    | sed 's/%//' \
    | awk 'BEGIN{s=0;n=0} {s+=$1; n++} END{ if(n==0){print 0; exit} printf "%.1f", s/n }')

if [[ -z "$avg" ]]; then
    echo "check-coverage: no coverage data found"
    exit 1
fi

# Compare floats (awk)
pass=$(awk -v a="$avg" -v t="$threshold" 'BEGIN{print (a+0 >= t+0) ? 1 : 0}')

printf 'coverage: %.1f%%  (threshold: %s%%)\n' "$avg" "$threshold"
if [[ "$pass" == "1" ]]; then
    echo "check-coverage: PASS"
    exit 0
fi
echo "check-coverage: FAIL — coverage below ${threshold}%"
echo "check-coverage: hint — look at packages with 0% in the report below"
go test -cover ./... 2>/dev/null | grep -E "coverage: 0.0%" | head -10
exit 1