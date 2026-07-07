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

## Deployment

**ff14-marketwatch** is deployed to [fly.io](https://fly.io) Tokyo (`nrt`) with [Neon](https://neon.tech) serverless Postgres.

- **Live URL**: https://ff14-marketwatch.fly.dev
- **CD**: push to `main` (touching `apps/ff14-marketwatch/`, `packages/`, or `apps/ff14-marketwatch/fly.toml`) automatically triggers build → test → deploy via GitHub Actions.

### First-time data load

After deploy, seed data in order (use the `ADMIN_TOKEN` set in fly secrets):

```bash
BASE=https://ff14-marketwatch.fly.dev
TOKEN=<your-ADMIN_TOKEN>

# 1) items list from wiki
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/scrape/wiki

# 2) TC/EN name translations
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/sync/translations

# 3) prices (~289s) — run inside VM to bypass fly edge timeout
fly ssh console
# inside VM:
# curl -X POST -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8080/api/v1/admin/scrape/prices
```

Full architecture diagram and ADR coming in M7.
