# Hive Scheduler Makefile
# ============================================
# Common operations:
#   make help           - Show all targets
#   make build          - Build all 4 services
#   make test           - Run tests with race + coverage
#   make docker-build   - Build all docker images
#   make docker-up      - Start all services via docker-compose
#   make docker-down    - Stop and remove containers
# ============================================

GO ?= go
GOFLAGS ?= -trimpath
LDFLAGS ?= -s -w -X main.Version=$(shell git describe --tags --always 2>/dev/null || echo dev) \
           -X main.Commit=$(shell git rev-parse --short HEAD 2>/dev/null || echo unknown) \
           -X main.BuildTime=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)

SERVICES := gateway scheduler monitor executor

# ============================================
# Help
# ============================================
.PHONY: help
help: ## Show this help
	@echo "Hive Scheduler Makefile"
	@echo ""
	@echo "Usage: make <target>"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
	  awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ============================================
# Build
# ============================================
.PHONY: build
build: ## Build all 4 services
	@mkdir -p bin
	@for svc in $(SERVICES); do \
		echo "Building $$svc..."; \
		CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o bin/$$svc ./cmd/$$svc || exit 1; \
	done
	@echo "✅ All binaries built in bin/"

.PHONY: build-%
build-%: ## Build a single service (e.g., make build-gateway)
	@mkdir -p bin
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags="$(LDFLAGS)" -o bin/$* ./cmd/$*
	@echo "✅ Built bin/$*"

# ============================================
# Test
# ============================================
.PHONY: test
test: ## Run tests with race detector
	$(GO) test -race ./...

.PHONY: test-cover
test-cover: ## Run tests with coverage report
	$(GO) test -race -coverprofile=coverage.out -covermode=atomic ./...
	$(GO) tool cover -func=coverage.out | tail -1
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "✅ Coverage report: coverage.html"

.PHONY: test-verbose
test-verbose: ## Run tests with verbose output
	$(GO) test -race -v ./...

.PHONY: bench
bench: ## Run benchmarks
	$(GO) test -bench=. -benchmem ./...

# ============================================
# Lint / Format
# ============================================
.PHONY: fmt
fmt: ## Format all Go code
	$(GO) fmt ./...
	@echo "✅ Formatted"

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

.PHONY: lint
lint: ## Run golangci-lint (requires installation)
	golangci-lint run --timeout=5m

.PHONY: tidy
tidy: ## Tidy go modules
	$(GO) mod tidy

# ============================================
# Docker
# ============================================
.PHONY: docker-build
docker-build: ## Build all docker images
	@for svc in $(SERVICES); do \
		echo "Building docker image: $$svc..."; \
		docker build --build-arg SERVICE=$$svc \
			--build-arg VERSION=$$(git describe --tags --always 2>/dev/null || echo dev) \
			--build-arg COMMIT=$$(git rev-parse --short HEAD 2>/dev/null || echo unknown) \
			--build-arg BUILD_TIME=$$(date -u +%Y-%m-%dT%H:%M:%SZ) \
			-t hive-scheduler/$$svc:latest . || exit 1; \
	done
	@echo "✅ All docker images built"

.PHONY: docker-build-%
docker-build-%: ## Build single docker image (e.g., make docker-build-gateway)
	docker build --build-arg SERVICE=$* -t hive-scheduler/$*:latest .
	@echo "✅ Built hive-scheduler/$*:latest"

.PHONY: docker-up
docker-up: ## Start all services via docker-compose
	docker compose up -d
	@echo "✅ Services started. Use 'docker compose ps' to check status."

.PHONY: docker-down
docker-down: ## Stop all services
	docker compose down

.PHONY: docker-clean
docker-clean: ## Stop and remove volumes
	docker compose down -v
	@echo "✅ All containers and volumes removed"

.PHONY: docker-logs
docker-logs: ## Tail logs from all services
	docker compose logs -f

.PHONY: docker-ps
docker-ps: ## Show service status
	docker compose ps

.PHONY: compose-validate
compose-validate: ## Validate docker-compose.yml
	docker compose config --quiet
	@echo "✅ docker-compose.yml is valid"

# ============================================
# Database
# ============================================
.PHONY: db-init
db-init: ## Initialize database schema
	mysql -h127.0.0.1 -uroot -p < scripts/init.sql

.PHONY: db-backup
db-backup: ## Backup database
	mysqldump -h127.0.0.1 -uroot -p hive_scheduler > backup-$$(date +%Y%m%d-%H%M%S).sql
	@echo "✅ Backup created"

# ============================================
# Cleanup
# ============================================
.PHONY: clean
clean: ## Remove build artifacts
	rm -rf bin/ coverage.out coverage.html
	@echo "✅ Cleaned"

.PHONY: nuke
nuke: clean docker-clean ## Full cleanup (binaries + docker + volumes)
	@echo "✅ Everything nuked"

.DEFAULT_GOAL := help