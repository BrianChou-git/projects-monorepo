# projects-monorepo

A Go monorepo containing **urlshortener** (production URL shortener) and **ff14-marketwatch** (FF14 军需品市場価格追蹤工具), managed via Go Workspaces (`go.work`), sharing a common PostgreSQL instance and infrastructure.

## Structure

```
projects-monorepo/
├── go.work                    # Go workspace: all modules
├── docker-compose.yml         # postgres + both apps
├── Makefile                   # dev shortcuts
├── apps/
│   ├── urlshortener/          # Production URL shortener
│   └── ff14-marketwatch/      # FF14 market price tracker (WIP)
├── packages/                  # Shared Go modules (stubs, impl in M1+)
│   ├── httpclient/
│   ├── logger/
│   ├── config/
│   └── database/
├── deployments/
│   └── postgres-init/         # Multi-DB init script
└── docs/                      # Planning documents
```

## Quick start

```bash
# Start postgres + both apps
make dev-up

# Check health
curl http://localhost:8080/health   # urlshortener
curl http://localhost:8081/health   # ff14-marketwatch

# Stop
make dev-down
```

## Apps

- [urlshortener](apps/urlshortener/README) — production-ready URL shortener with chi, pgx, goose, sqlc
- ff14-marketwatch — market price tracker (skeleton; M1–M7 in progress)

## Development

```bash
make build   # go build all apps
make test    # go test all apps
make lint    # golangci-lint all apps
make sync    # go work sync
```
