# CLAUDE.md — projects-monorepo 協作指引

> 這份文件提供 Claude 理解本 monorepo 所需的完整背景，
> 包含架構決策、里程碑狀態、技術棧與協作規範。
> 詳細策略規格見 `docs/FF14_MarketWatch_Plan.md`，M0 執行紀錄見 `docs/M0_Handoff_Brief.md`。

---

## 專案背景

這是一個 Go monorepo，包含兩個 app：

1. **urlshortener** — 既有的生產級短網址服務（已完成，維持穩定）
2. **ff14-marketwatch** — FF14 籌備軍需品市場價格追蹤工具（開發中）

ff14-marketwatch 的目標：每天軍需品池更新後，玩家能快速查看繁中服各物品的最低價與日均銷量，判斷「自己做划算」還是「市場板買划算」。資料來源是灰機 wiki（物品清單）與 Universalis API（即時價格）。

---

## Monorepo 結構

```
projects-monorepo/
├── go.work                        # Go Workspaces，管理所有 module
├── go.work.sum
├── Makefile                       # make build / test / lint / dev-up
├── docker-compose.yml             # postgres（雙 DB）+ urlshortener + ff14
├── CLAUDE.md                      # 本文件
├── README.md
├── .github/
│   ├── pull_request_template.md
│   └── workflows/
│       ├── urlshortener-ci.yml    # 只在 apps/urlshortener/** 變動時觸發
│       └── ff14-ci.yml            # 只在 apps/ff14-marketwatch/** 變動時觸發
├── apps/
│   ├── urlshortener/              # module: .../apps/urlshortener
│   └── ff14-marketwatch/          # module: .../apps/ff14-marketwatch
├── packages/                      # 共用 module 骨架（M1+ 才實作）
│   ├── httpclient/
│   ├── logger/
│   ├── config/
│   └── database/
├── deployments/
│   └── postgres-init/             # init-multi-db.sh：建立雙 DB
└── docs/
    ├── FF14_MarketWatch_Plan.md
    └── M0_Handoff_Brief.md
```

---

## 技術棧（已拍板，不重新討論）

| 項目 | 選擇 |
|---|---|
| Monorepo 工具 | Go Workspaces（`go.work`） |
| Go 版本 | 1.25.0 |
| HTTP router | `github.com/go-chi/chi/v5` |
| DB driver | `github.com/jackc/pgx/v5` |
| Config | `github.com/kelseyhightower/envconfig` + `github.com/joho/godotenv` |
| Migrations | `github.com/pressly/goose/v3` |
| DB codegen | `sqlc`（postgresql engine） |
| Rate limit | `golang.org/x/time/rate` |
| Logging | 標準庫 `log/slog`（JSON handler） |
| Linting | `golangci-lint` |
| DB | PostgreSQL 16（共用 instance，各自獨立 database） |
| 前端 | 待定（Next.js / SvelteKit / htmx+templ 擇一，M5） |

Module paths：
- `github.com/BrianChou-git/projects-monorepo/apps/urlshortener`
- `github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch`
- `github.com/BrianChou-git/projects-monorepo/packages/<name>`

---

## 里程碑狀態

| 階段 | 狀態 | 內容 |
|---|---|---|
| **M0** 環境 | ✅ 完成 | monorepo、go.work、docker-compose、urlshortener 搬遷、ff14 骨架 |
| **M1** Universalis client | 🔜 下一步 | HTTP client、批次 fetch、單元測試（httptest mock） |
| **M2** Wiki scraper | 待辦 | MediaWiki API、wikitext 解析、upsert、admin API 觸發 |
| **M3** API server | 待辦 | chi handler、repository、service 層、`/dashboard` 端點 |
| **M4** Scheduler | 待辦 | cron、pg_try_advisory_lock、scrape_jobs |
| **M5** 前端 | 待辦 | 三頁面、OpenAPI codegen |
| **M6** 部署 | 待辦 | Dockerfile、fly.io、CI deploy |
| **M7** Portfolio 加分 | 待辦 | ADR、integration test、README 架構圖 |

---

## ff14-marketwatch 核心設計決策

### 資料來源

- **物品清單**：`https://ff14.huijiwiki.com/api.php?action=parse&page=筹备军需品列表&prop=wikitext` — MediaWiki API，取 wikitext，用 regex 抽取 `{{物品图标|名稱|id}}`，id 即 FFXIV item ID
- **市場價格**：`GET https://universalis.app/api/v2/{worldDcRegion}/{itemIds}` — 一次最多 100 個 ID；v1 固定查繁中服 DC「陸行鳥」

### 關鍵 Universalis 欄位

```
minPrice / minPriceNQ / minPriceHQ   → 最低掛單價
regularSaleVelocity                  → 日均銷量（直接用，不需自己算）
```

### 範圍限制（v1）

- 只支援繁中服（陸行鳥 DC），World 清單寫死在 config
- 籌備物品總表是半靜態資料，手動觸發 `POST /api/v1/admin/scrape/wiki` 匯入
- 價格才是排程更新（每 30 分鐘）

### DB Schema 摘要

三張主表：`items`（物品）、`market_snapshots`（價格快照）、`scrape_jobs`（作業紀錄）
加一個 view：`latest_market`（每個 item+world 的最新快照）

### Scheduler 策略

方案 A（已選）：單一 binary 內建 `robfig/cron`，同一個 process 跑 HTTP server + 排程。scale out 時用 `pg_try_advisory_lock` 防重複執行。

---

## 開發工作流程

**所有改動都走 PR，不直接 push main。**

```bash
git checkout main && git pull
git checkout -b feat/your-feature   # 或 fix/ chore/ refactor/
# ... 改動 ...
git add . && git commit -m "feat: ..."
git push -u origin feat/your-feature
# 到 GitHub 開 PR
```

PR 合併條件：CI (`Lint & Test`) 通過。

### 常用指令

```bash
make build        # go build ./apps/urlshortener/... && ./apps/ff14-marketwatch/...
make test         # go test 所有 app
make lint         # golangci-lint 所有 app
make sync         # go work sync
make dev-up       # docker compose up -d --build
make dev-down     # docker compose down
make dev-logs     # docker compose logs -f

# 健康檢查
curl http://localhost:8080/health   # urlshortener
curl http://localhost:8081/health   # ff14-marketwatch

# 確認雙 DB 建立
docker exec monorepo-postgres psql -U postgres -lqt | cut -d \| -f 1
```

---

## 給 Claude 的協作規範

### 請做

- 遵循 urlshortener 的既有 pattern（chi router、pgx、goose migration、sqlc、slog）
- ff14-marketwatch 新增 handler 時一律放 `internal/handler/`，業務邏輯放 `internal/service/`
- 每個新功能搭配對應單元測試；integration test 用 `testcontainers-go`（M2+）
- migration 檔案命名：`NNN_description.sql`，放 `internal/db/migrations/`
- sqlc query 放 `internal/db/query/`，跑 `sqlc generate` 產出 `internal/db/`
- PR 說明填 `.github/pull_request_template.md` 的格式

### 不要做

- 不要改 urlshortener 的業務邏輯（只有 import path 搬遷是允許的）
- 不要實作 `packages/` 內的 stub（等 M1~M3 需要時再補）
- 不要建 GitHub repo 或 push（由使用者操作）
- 不要動 `D:\ForCoding\GoProject\src\urlshortener\`（原始備份）
- 不要動 `D:\ForCoding\GoProject\src\PlayGround\`

### 遇到狀況

| 狀況 | 處理方式 |
|---|---|
| urlshortener 測試在新位置跑不過 | 確認 import path；若是業務邏輯問題，回報使用者，不自行修改 |
| DB migration 有衝突 | 不覆蓋既有 migration；新增新版號的 migration 檔 |
| Universalis API 5xx | 指數退避；失敗的 item 標記下次優先重試 |
| 任何驗收條件過不了 | 誠實標記 ✗ 並說明原因，不矇混打勾 |
