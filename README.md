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

## Deployment

### ff14-marketwatch

Hosted on **Render** (Singapore, free tier) with **Neon** (serverless Postgres, Singapore region) as the external database.

**Live URL:** `https://<ff14-marketwatch>.onrender.com` _(placeholder — update after first deploy)_

**CD:** push to `main` → `ff14-ci` GitHub Actions runs → on green, Render auto-deploys via `autoDeployTrigger: checksPass`.

**First-time setup** (user-side, one-time):
1. Create a Neon project (region: `ap-southeast-1`), copy the **direct** (non-pooler) connection string with `?sslmode=require`.
2. In Render: New → Blueprint → connect `projects-monorepo` → Render reads `render.yaml` at repo root.
3. Fill in the `sync: false` secrets in the Render dashboard: `DATABASE_URL`, `ADMIN_TOKEN`, `WIKI_USER_AGENT`, `UNIVERSALIS_USER_AGENT`.

**Seeding data** (after first deploy):

```bash
BASE=https://<your-render-service>.onrender.com
TOKEN=<ADMIN_TOKEN>

# Wiki item list + translations — fast, can run against live URL
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/scrape/wiki
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/sync/translations

# Prices (~289 s across 9 worlds) — run locally against the same Neon DB
# Set DATABASE_URL in local .env to the Neon direct URL, then:
make dev-up
curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8081/api/v1/admin/scrape/prices
```

> **Note:** Render free tier suspends after 15 minutes of inactivity. The first request after suspension incurs a cold-start delay of ~30–60 s, which is normal. Architecture diagram and ADR will be added in M7.

## Development

```bash
make build   # go build all apps
make test    # go test all apps
make lint    # golangci-lint all apps
make sync    # go work sync
```
