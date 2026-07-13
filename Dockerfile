# syntax=docker/dockerfile:1.6
# ============================================
# Hive Scheduler - Multi-stage Dockerfile
# Usage:
#   docker build --build-arg SERVICE=gateway -t hive-gateway .
#   docker build --build-arg SERVICE=scheduler -t hive-scheduler .
#   docker build --build-arg SERVICE=monitor -t hive-monitor .
#   docker build --build-arg SERVICE=executor -t hive-executor .
# ============================================

ARG GO_VERSION=1.22

# ---- Stage 1: Build ----
FROM golang:${GO_VERSION}-alpine AS builder

# Build deps for cgo / git
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /src

# Cache go.mod/go.sum first
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy source
COPY . .

# Build args
ARG SERVICE
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown

# Build the service binary
# -trimpath: strip local paths for reproducibility
# -ldflags: inject version info, strip debug info, disable cgo
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    test -n "${SERVICE}" || (echo "SERVICE build-arg is required" && exit 1) && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
        -trimpath \
        -ldflags="-s -w \
            -X main.Version=${VERSION} \
            -X main.Commit=${COMMIT} \
            -X main.BuildTime=${BUILD_TIME}" \
        -o /out/${SERVICE} \
        ./cmd/${SERVICE}

# ---- Stage 2: Runtime ----
FROM alpine:3.19 AS runtime

# Runtime deps: ca-certs, tzdata, curl (for healthcheck), bash
RUN apk add --no-cache ca-certificates tzdata curl bash

# Non-root user
RUN addgroup -S hive && adduser -S hive -G hive

WORKDIR /app

# Copy binary from builder
ARG SERVICE
COPY --from=builder /out/${SERVICE} /app/service

# Copy configs (read-only)
COPY --chown=hive:hive configs /app/configs

# Switch to non-root
USER hive

# Expose common ports (overridable per service)
# Gateway:    8080 (HTTP), 9090 (Metrics)
# Scheduler:  8080 (HTTP), 9090 (Metrics)
# Monitor:    8080 (HTTP)
# Executor:   8080 (HTTP), 9091 (gRPC)
EXPOSE 8080 9090 9091

# Healthcheck (uses /health; all 4 services expose this endpoint)
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD curl -fsS http://localhost:8080/health || exit 1

# ENTRYPOINT expects SERVICE arg from `docker run --entrypoint ...`
# or from docker-compose `command:`. We avoid shell form so the image
# could later be switched to distroless.
ARG SERVICE
ENTRYPOINT ["/app/service"]