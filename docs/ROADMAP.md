# Roadmap

> **現況 / Current state**: v1 is live on Render. The backend (M0–M3c), frontend (M5a–M5c), and deployment (M6b) are complete. This document records what comes next and why certain things are not done yet.
>
> 中文：v1 已部署在 Render。本文記錄下一步計畫，以及某些功能尚未實作的原因。

---

## A. Product Roadmap (v1.x)

These are feature expansions that require new data sources or significant backend additions. Each builds on the v1 foundation.

> 中文摘要：以下為 v1.x 產品功能方向，各條均需新資料來源或顯著後端擴充。

### Recipe-based True ROI (highest priority)

v1's `revenue` metric is `min_price × daily_sale_velocity` — market turnover, not true return on investment. Players cannot tell whether crafting an item is profitable without knowing the cost of materials.

v1.x plan:
- Fetch `Recipe.csv` from `xivapi/ffxiv-datamining`
- Store `recipes(item_id, ingredient_id, quantity)` in a new table
- Recursively compute `craft_cost = sum(ingredient.min_price × quantity)` (memoized, handles multi-level recipes)
- Add `true_roi = (sell_price - craft_cost) / craft_cost` alongside `revenue` on the Dashboard

See also: [ADR-0006](adr/0006-revenue-naming.md)

### Daily Star Item Tracking

The daily grand company supply duty marks one item per day with a ★ bonus (3× XP, increased gil). v1 does not track which item has the star today.

v1.x plan: add a `daily_supply_quest` table; source the daily star from community API, Dalamud plugin data, or the wiki's daily page.

### Multi-Source Cross-Check (XIVAPI)

Currently item data comes from a single source (灰機 wiki). Cross-referencing with [XIVAPI](https://v2.xivapi.com/) would catch name mismatches and allow fallback if the wiki is unavailable.

v1.x plan: periodic cross-check job; surface conflicts in an alert log; use XIVAPI as primary fallback if the Cloudflare workaround breaks (see [ADR-0005](adr/0005-wiki-rendered-html-cloudflare.md)).

### Expand to Gathering Supply Items

The gathering jobs (miner, botanist, fisher) have a separate supply list (`籌備補給品列表`). The parser structure is similar but the wiki page layout differs slightly.

v1.x plan: extend the wiki scraper with a second page target; validate that the parser abstraction is clean enough to support both without code duplication.

### Wiki Change Auto-Detection

The item catalog is semi-static but does change with game patches. Currently, re-scraping requires a manual admin trigger.

v1.x plan: poll `?action=query&prop=revisions&rvprop=timestamp` (extremely lightweight) on a daily schedule; trigger a full scrape only when the page's last-modified timestamp changes.

---

## B. Engineering Known Limitations & Future Work

These are technical gaps in the current implementation. They are recorded here — not as blocking issues, but as honest documentation of trade-offs made to ship v1.

> 中文摘要：以下為 v1 的工程層面已知限制，記錄取捨原因，非阻塞問題。

---

### Scheduler Not Yet Implemented (M4)

**Current state**: Price updates are manual — triggered via the `/admin` page or a `curl` call. There is no automatic price refresh.

**Why not done yet**: Three platform constraints that interact badly together:
1. **Render free tier suspends after 15 minutes of inactivity** — an in-process cron (`robfig/cron`) would be killed before it could fire on the next 30-minute interval after the service wakes up
2. **A full per-world price scrape takes ~289 seconds** (9 worlds × ~1,960 items, batched at 100 items/request with Universalis rate limits) — well over chi's original 60-second handler timeout, and close to a 5-minute limit on Render free tier request handling
3. **Universalis API latency is variable** — a scrape that finishes in 289 s locally may take longer under load

**Planned approach (M4)**: decouple the scrape trigger from the HTTP request lifecycle — accept the POST, respond immediately, run the scrape in a background goroutine. On a paid Render plan (always-on), an in-process `robfig/cron` would be sufficient. For the free tier, an external trigger (cron job on a separate always-on host, or a Render cron job service) calling `POST /api/v1/admin/scrape/prices` is more reliable.

---

### `/admin` UI Is Publicly Visible

**Current state**: The `/admin` HTML page is publicly accessible. Write actions (scrape wiki, scrape prices, sync translations) are protected by bearer token authentication (`Authorization: Bearer <token>`). However, any visitor can see the admin UI and the job history table.

**Why accepted for v1**: The job history table contains only operational metadata (timestamps, item counts, status) — no user data, no secrets. The actions themselves are protected. For a portfolio project with no real users, this is a reasonable trade-off.

**Planned improvement**: Add a UI gate — if no token is found in `sessionStorage` (not `localStorage`, to reduce persistence risk on shared machines), show only the token input field and hide the functional controls. Switching from `localStorage` to `sessionStorage` also means the token clears when the browser tab is closed.

---

### urlshortener Not Yet in Shared Render Blueprint

**Current state**: `ff14-marketwatch` deploys via the root `render.yaml` Render Blueprint. `urlshortener` is managed separately in the Render dashboard.

**Why not yet unified**: The Blueprint file (`render.yaml`) must live at the repo root (Render platform requirement). Adding `urlshortener` requires confirming there is no name collision with any existing Render dashboard service, and coordinating the migration to avoid downtime.

**Planned improvement**: Add a second service block to `render.yaml` for `urlshortener` (`dockerfilePath: apps/urlshortener/Dockerfile`, `dockerContext: .`) so the entire monorepo's deployment is managed from a single Blueprint manifest.

---

### Dead Cursor Helper in Web Layer (Post-M5c)

**Current state**: `internal/web/handlers.go` contains a cursor encoding/decoding helper that was written for the Items list in M5a. After M5c switched the web Items list to offset-based pagination (to support stable job-grouped ordering), the web layer no longer calls this helper — it is dead code.

The JSON API (`internal/handler/cursor.go`) still uses cursor-based pagination for `/api/v1/items` and this should not change (cursor is correct for the JSON API's id-ordered results).

**Planned improvement**: Remove the unused cursor helper from `internal/web/handlers.go` in a small cleanup PR.

---

### Wiki Scraping Requires a Residential IP

**Current state**: The Cloudflare bypass (`DisableHTTP2: true` + browser User-Agent) works from a local development machine on a residential IP. Render's cloud IP ranges are likely flagged by Cloudflare's bot detection, meaning `POST /api/v1/admin/scrape/wiki` will likely fail when triggered from the production environment.

**Why accepted for v1**: The wiki item catalog is semi-static (changes only on major game patches). Scraping from a local machine and then deploying is a workable manual flow.

**Planned improvement**: If the workaround breaks, the priority fallback is `Data:GCSupplyDuty.json` (`?action=raw`, which bypasses Cloudflare's rendered-page challenge) combined with XIVAPI for names. Longer-term: contact the wiki maintainers for an API key or IP whitelist. See [ADR-0005](adr/0005-wiki-rendered-html-cloudflare.md) for the full fallback list.

---

### Query-Layer Nullable Serialization Inconsistency

**Current state**: The public query endpoints (`/api/v1/items`, `/api/v1/items/{id}`, `/api/v1/items/{id}/history`, `/api/v1/dashboard`) marshal nullable fields straight from sqlc's `sql.NullString` / `sql.NullInt32`, producing two-field objects like `{"String":"木材","Valid":true}` — a client must read `.Valid` to know whether a value is present. The admin `/api/v1/admin/jobs` endpoint, by contrast, uses a DTO with pointer types (`*string` / `*int32`) and produces idiomatic JSON `null`. Both conventions are documented as-is in `apps/ff14-marketwatch/openapi.yaml`.

**Why accepted for v1**: The web UI (the primary consumer) reads these fields server-side via templ, where the `sql.Null*` shape is convenient. The JSON API is secondary. Normalizing was deferred to avoid a breaking change late in v1.

**Planned improvement (M8 / v2 API cleanup)**: Switch the response structs in `internal/handler/items.go` and `dashboard.go` to pointer types (`*string` / `*int32`), aligning with the admin DTO pattern. This is a **breaking change** for JSON API clients (they must update parsing from `{String,Valid}` to plain `null`), so it belongs in a coordinated v2 API pass. Surfaced while authoring the OpenAPI spec (M7b).
