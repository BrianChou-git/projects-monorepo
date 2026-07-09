# FF14 MarketWatch — projects-monorepo

**A Go monorepo tracking Final Fantasy XIV grand company supply duty market prices on the Traditional Chinese servers (陸行鳥 DC).**

> 追蹤 FF14 大國防聯軍籌備物品在繁中服的市場行情，讓玩家快速判斷「自己做划算」還是「市場板買划算」。

---

## Live Demo

**`https://ff14-marketwatch.onrender.com`**

> Hosted on Render free tier. The first request after 15 minutes of inactivity incurs a ~30–60 s cold-start delay — this is expected.
>
> 部署在 Render 免費方案。閒置 15 分鐘後首次請求會有約 30–60 秒冷啟動延遲，屬正常現象。

---

## Screenshots

> **TODO (使用者補)**: Please add four screenshots to `docs/images/` and replace the placeholders below.
> 建議截圖：Dashboard 排行榜 / Items 列表 + filter / Item 詳情 + 走勢圖 / Admin 頁。

<!-- Dashboard screenshot -->
<!-- ![Dashboard — Revenue leaderboard](docs/images/dashboard.png) -->

<!-- Items list screenshot -->
<!-- ![Items list with job filter and pagination](docs/images/items.png) -->

<!-- Item detail screenshot -->
<!-- ![Item detail with world selector and 7-day price chart](docs/images/item-detail.png) -->

<!-- Admin page screenshot -->
<!-- ![Admin page — scrape controls and job history](docs/images/admin.png) -->

*Screenshots pending — see [docs/images/](docs/images/) once added.*

---

## Features

- **Revenue leaderboard** — Dashboard ranking all supply duty items by `revenue_max = max(price_nq × velocity_nq, price_hq × velocity_hq × 2)` across the 陸行鳥 DC; HQ gets a 2× weight for the double-XP bonus
- **Per-world price breakdown** — Item detail page shows current lowest price and daily sale velocity for each of the 8 worlds in 陸行鳥 DC plus the DC aggregate
- **7-day price trend** — Server-side SVG chart (zero JS, zero CDN) rendered per world
- **Item catalog** — ~1,960 items with Traditional Chinese / Simplified Chinese / English names, sourced from 灰機 wiki + datamining CSV
- **Admin scrape controls** — Manual triggers for wiki scrape, price update (all 9 worlds), and translation sync via a bearer-token-protected page

> 功能摘要：revenue 排行榜（含 HQ 雙倍 XP 加權）、per-world 最低價與日均銷量、7 天走勢圖（server-side SVG）、三語物品名、admin 手動觸發 scrape。

---

## Tech Stack

| Layer | Technology |
|---|---|
| Language | Go 1.25 |
| HTTP router | [chi v5](https://github.com/go-chi/chi) |
| Database driver | [pgx v5](https://github.com/jackc/pgx) |
| SQL codegen | [sqlc](https://sqlc.dev) |
| Schema migrations | [goose v3](https://github.com/pressly/goose) (embedded in binary) |
| HTML templates | [templ](https://templ.guide) (compile-time type-safe) |
| Partial updates | [htmx](https://htmx.org) |
| CSS | Tailwind CSS v4 standalone (no npm/Node) |
| Database | [Neon](https://neon.tech) (serverless PostgreSQL, `ap-southeast-1`) |
| Hosting | [Render](https://render.com) (Singapore, free tier) |
| CI | GitHub Actions (path-filtered per app) |
| Monorepo | Go Workspaces (`go.work`) |

---

## Architecture

### Component Diagram

```mermaid
graph LR
    subgraph Sources["Data Sources"]
        WIKI["灰機 wiki<br/>(behind Cloudflare)"]
        UNIV["Universalis API<br/>(market prices)"]
        CSV["Datamining CSV<br/>(TC / EN names)"]
    end

    subgraph Binary["ff14-marketwatch binary (Render)"]
        SCRAPER["Scraper Service<br/>(admin-triggered)"]
        ROUTER["chi Router"]
        WEB["Web Handlers<br/>(templ + htmx)"]
        API["JSON API<br/>/api/v1/*"]
        SCHED["Scheduler<br/>(planned — M4)"]
    end

    subgraph DB["Neon PostgreSQL"]
        ITEMS["items"]
        SNAPS["market_snapshots"]
        JOBS["scrape_jobs"]
    end

    WIKI -->|"HTML parse<br/>(DisableHTTP2)"| SCRAPER
    UNIV -->|"batch fetch<br/>9 worlds"| SCRAPER
    CSV -->|"TC + EN<br/>translation"| SCRAPER
    SCRAPER -->|upsert| DB
    SCHED -.->|"planned (M4)"| SCRAPER

    ROUTER --> WEB
    ROUTER --> API
    WEB -->|sqlc queries| DB
    API -->|sqlc queries| DB

    BROWSER["Browser"] -->|HTTPS| RENDER["Render.com"]
    RENDER --> ROUTER
```

### Data Flow Diagram

```mermaid
flowchart TD
    A["Admin triggers scrape<br/>(/admin page or curl)"] --> B["Scrape wiki HTML<br/>(9 job pages, Cloudflare bypass)"]
    B --> C["Upsert ~1960 items → Neon"]
    A --> D["Fetch prices from Universalis<br/>(9 worlds × batches of 100 items)"]
    D --> E["Insert market_snapshots → Neon<br/>(~17,667 rows per full scrape)"]
    A --> F["Sync TC/EN translations<br/>(datamining CSV)"]
    F --> G["Update items.name_tc / name_en → Neon"]

    H["User requests page"] --> I["Render serves request via chi"]
    I --> J{"Route"}
    J -->|"GET /"| K["DashboardService<br/>queries latest_market view"]
    J -->|"GET /items"| L["ItemService.ListPaged<br/>job-grouped + offset pagination"]
    J -->|"GET /items/id"| M["ItemService.Get + History<br/>per-world snapshot + 7-day history"]
    K --> N["templ renders HTML<br/>+ htmx partial updates"]
    L --> N
    M --> N["templ renders HTML<br/>+ server-side SVG chart"]
    N --> O["Browser"]
```

> **Note**: The Scheduler box in the component diagram is **planned (M4)** — price updates are currently manual via the `/admin` page. See [docs/ROADMAP.md](docs/ROADMAP.md) for the platform-constraint rationale.

---

## Quickstart (Local Dev)

### Prerequisites

- Go 1.25+
- Docker Desktop (running)

### Start

```bash
git clone https://github.com/BrianChou-git/projects-monorepo.git
cd projects-monorepo

# Start Postgres + both apps
make dev-up

# Health checks
curl http://localhost:8080/health   # urlshortener
curl http://localhost:8081/health   # ff14-marketwatch → {"status":"ok"}

# Open in browser
open http://localhost:8081          # Dashboard (empty until seeded)
```

### Seed Data (first time)

```bash
TOKEN=your-admin-token   # set ADMIN_TOKEN in apps/ff14-marketwatch/.env

# 1. Scrape item catalog from wiki (~30 s, requires residential IP — see note below)
curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8081/api/v1/admin/scrape/wiki

# 2. Sync TC/EN translations from datamining CSV (~10 s)
curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8081/api/v1/admin/sync/translations

# 3. Fetch prices for all 9 worlds (~289 s)
curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8081/api/v1/admin/scrape/prices
```

> **Wiki scrape note**: `ff14.huijiwiki.com` sits behind Cloudflare. The scraper uses `DisableHTTP2` + a browser User-Agent to bypass bot filtering, but this works only from a residential IP. Cloud IPs (including Render) are likely blocked. See [ADR-0005](docs/adr/0005-wiki-rendered-html-cloudflare.md).

### Stop

```bash
make dev-down
```

### Other dev commands

```bash
make build   # go build all apps
make test    # go test all apps
make lint    # golangci-lint all apps
make sync    # go work sync
```

---

## Deployment

Hosted on **Render** (Singapore) with **Neon** (serverless PostgreSQL, `ap-southeast-1`) as the external database.

**Continuous deployment**: push to `main` → `ff14-ci` GitHub Actions runs → on green, Render auto-deploys via `autoDeployTrigger: checksPass`.

### First-time setup

1. Create a **Neon** project (region `ap-southeast-1`); copy the **direct** (non-pooler) connection string with `?sslmode=require`
2. In Render: **New → Blueprint** → connect this repo → Render reads `render.yaml` at repo root
3. In the Render dashboard, set the `sync: false` secrets: `DATABASE_URL`, `ADMIN_TOKEN`, `WIKI_USER_AGENT`, `UNIVERSALIS_USER_AGENT`

### Seeding production

```bash
BASE=https://ff14-marketwatch.onrender.com
TOKEN=<ADMIN_TOKEN>

# Wiki + translations (can run against live URL if on residential IP)
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/scrape/wiki
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/sync/translations

# Prices — run locally pointing at the same Neon DB (avoids Render timeout)
# Set DATABASE_URL in local .env to the Neon direct URL, then:
make dev-up
curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8081/api/v1/admin/scrape/prices
```

---

## Project Structure

```
projects-monorepo/
├── go.work                          # Go Workspaces — all modules
├── go.work.sum
├── Makefile                         # build / test / lint / dev-up / dev-down
├── docker-compose.yml               # postgres + both apps
├── render.yaml                      # Render Blueprint (ff14-marketwatch)
├── apps/
│   ├── urlshortener/                # Production URL shortener (stable)
│   └── ff14-marketwatch/            # This project
│       ├── cmd/api/main.go          # Entry point — chi router setup
│       ├── internal/
│       │   ├── config/              # envconfig + godotenv
│       │   ├── db/                  # sqlc-generated queries + goose migrations (embedded)
│       │   ├── handler/             # JSON API handlers (/api/v1/*)
│       │   ├── middleware/          # Bearer auth
│       │   ├── service/             # Business logic (items, dashboard, scraper)
│       │   ├── translation/         # TC + EN datamining CSV pipeline
│       │   ├── universalis/         # Universalis API client
│       │   ├── web/                 # templ templates + htmx handlers + SVG chart
│       │   └── wiki/                # MediaWiki HTML scraper
│       ├── integration/             # Integration tests (testcontainers-go)
│       └── web-src/                 # Tailwind CSS input
├── packages/
│   └── httpclient/                  # Shared HTTP client (retry, rate limit, DisableHTTP2)
├── deployments/
│   └── postgres-init/               # Multi-DB init script
└── docs/
    ├── adr/                         # Architecture Decision Records (0001–0006)
    ├── ROADMAP.md                   # Product v1.x + engineering future work
    └── images/                      # Screenshots (TODO: add after deploy)
```

---

## Architecture Decisions

Key architectural decisions are recorded in [`docs/adr/`](docs/adr/):

| ADR | Decision |
|---|---|
| [0001](docs/adr/0001-go-workspaces-monorepo.md) | Go Workspaces for the monorepo (vs single module / Bazel) |
| [0002](docs/adr/0002-postgresql-sqlc-goose.md) | PostgreSQL + sqlc + goose (vs ORM / GORM) |
| [0003](docs/adr/0003-chi-router.md) | chi router (vs net/http ServeMux / gin) |
| [0004](docs/adr/0004-htmx-templ-tailwind.md) | htmx + templ + Tailwind v4 (vs React SPA) |
| [0005](docs/adr/0005-wiki-rendered-html-cloudflare.md) | Wiki: rendered HTML + Cloudflare workaround (vs wikitext API) |
| [0006](docs/adr/0006-revenue-naming.md) | Revenue naming instead of "ROI" (v1 excludes craft cost) |

---

## API

REST JSON API under `/api/v1`. Key endpoints:

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/dashboard` | Revenue leaderboard (top 50, DC aggregate) |
| `GET` | `/api/v1/items` | Item list with cursor pagination and job filter |
| `GET` | `/api/v1/items/{id}` | Item detail with latest market data per world |
| `GET` | `/api/v1/items/{id}/history` | 7-day price history per world |
| `POST` | `/api/v1/admin/scrape/wiki` | Trigger wiki item catalog scrape *(bearer auth)* |
| `POST` | `/api/v1/admin/scrape/prices` | Trigger price update (all 9 worlds) *(bearer auth)* |
| `POST` | `/api/v1/admin/sync/translations` | Sync TC/EN translations from datamining CSV *(bearer auth)* |
| `GET` | `/api/v1/admin/jobs` | List recent scrape jobs *(bearer auth)* |

> OpenAPI specification: `openapi.yaml` *(coming in M7b)*

---

## Roadmap

See [`docs/ROADMAP.md`](docs/ROADMAP.md) for:
- **Product v1.x**: Recipe-based true ROI, daily star item tracking, XIVAPI cross-check, gathering supply items, wiki auto-detection
- **Engineering**: Scheduler (M4), `/admin` UI gating, urlshortener Blueprint consolidation, and other known limitations with their rationale

---

## License

This project is for portfolio and demo purposes.

**Author**: [BrianChou-git](https://github.com/BrianChou-git)
