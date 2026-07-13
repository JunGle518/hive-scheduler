# Contributing to Hive Scheduler

Thanks for your interest in improving Hive Scheduler! This document covers the
basics you'll need to send a clean pull request.

## Setup

```bash
# 1. Install Go 1.22+
go version

# 2. Install Node 20+ (for the web frontend)
node --version

# 3. Clone and build
git clone https://github.com/hive-scheduler/hive-scheduler.git
cd hive-scheduler
make build
make test
```

## Workflow

1. **Fork** the repo and create a topic branch:
   `git checkout -b feat/short-description`
2. Make your changes. Keep commits focused and write descriptive messages.
3. **Test** your changes:
   ```bash
   make test          # unit tests
   make lint          # golangci-lint (requires installation)
   make build         # confirm everything still compiles
   ```
4. Update documentation if you changed a public API or CLI flag.
5. Open a Pull Request against `main`.

## Coding Standards

### Go

- Run `gofmt -w .` before committing.
- Run `go vet ./...` — CI will fail otherwise.
- All new public types/functions should have a Go doc comment.
- Aim for **>70% test coverage** on new packages.
- Use `errors.Is` / `errors.As` instead of `==` for error comparison.
- Context must be the **first parameter** of any blocking function.

### Frontend

- Follow Vue 3 Composition API style.
- All new components should have at least one `*.spec.js` test (Vitest).
- No `console.log` in committed code — use the shared logger.

### SQL

- Schema changes must come with an `ALTER TABLE` migration script in
  `scripts/migrations/` (numbered: `001_init.sql`, `002_*.sql`, ...).
- Update `init.sql` to match the **post-migration** state so fresh installs
  see the same shape as upgraded ones.

## Commit Messages

We loosely follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat(gateway): add rate limiting middleware
fix(scheduler): avoid double dispatch on retry
docs(readme): update deployment instructions
refactor(executor): extract worker pool interface
test(cron): add dedup coverage
```

## Pull Request Checklist

- [ ] Code is formatted (`gofmt -w .`)
- [ ] Tests added for new logic
- [ ] `make test` passes locally
- [ ] `make build` passes locally
- [ ] Documentation updated (README / DEPLOYMENT / inline comments)
- [ ] No hardcoded secrets, IPs, or credentials
- [ ] Diff is focused — avoid drive-by refactors

## Reporting Bugs

Open a GitHub issue with:

1. **What you did** (the steps to reproduce)
2. **What you expected**
3. **What actually happened** (logs, stack trace, screenshot)
4. **Environment** (Go version, OS, deployment method)

## Security Issues

**Do not** open a public issue for security vulnerabilities. Email
`security@hive-scheduler.com` with details and we'll respond within 48 hours.

## Code of Conduct

Be respectful. We're all here to build something useful.