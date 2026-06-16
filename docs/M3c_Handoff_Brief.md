# M3c Hand-off Brief: Admin Endpoints + Bearer Auth + 移除 Debug Endpoints

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付一支 `feat/m3c-admin-api` PR，CI 全綠、§5 驗收條件全部 ✓ + PR description 全文貼回對話。

---

## 0. 先讀這些再開始

你是新 session（`/clear` 過）。動工前**至少**讀完：

1. `CLAUDE.md` — 執行環境、PR workflow、**「Go 開發踩坑備忘」**、**「給 Claude 的協作規範 → 工具選用」**
2. `docs/FF14_MarketWatch_Plan.md` §7（API 設計）— 既有 admin endpoints 規劃
3. `docs/Journal.md` — M0~M3b 累積學習
4. `docs/M3a_Handoff_Brief.md` §3.5（Translation pipeline）— admin sync/translations 會用到既有 `translation.FetchAndSync`
5. `apps/urlshortener/` — chi auth middleware 風格（雖然 urlshortener 沒 bearer auth，但其他 middleware 模式可參考）
6. `apps/ff14-marketwatch/internal/db/` — sqlc 生成的 `CreateScrapeJob` / `FinishScrapeJob` 已在 M3a 完成、`ListRecentScrapeJobs` 也已有
7. `apps/ff14-marketwatch/internal/wiki/` 與 `internal/universalis/` 與 `internal/translation/` — admin scraper 會包這三個 client
8. `apps/ff14-marketwatch/internal/handler/` 與 `internal/service/` — M3b 建立的 pattern，admin handler/service 鏡像它

---

## 1. 目標

讓 `ff14-marketwatch` 對外提供 **4 個 admin endpoints**（bearer auth 保護）：

1. `POST /api/v1/admin/scrape/wiki` — 觸發 wiki scraper，把 1962 物品 upsert 進 items 表
2. `POST /api/v1/admin/scrape/prices` — 觸發 Universalis batch fetch，把繁中服「陸行鳥 DC」所有 items 的最新市場資料 insert 進 market_snapshots 表
3. `POST /api/v1/admin/sync/translations` — 觸發 TC + EN datamining CSV fetch，update items.name_tc / name_en
4. `GET /api/v1/admin/jobs` — 列出最近的 scrape_jobs（含狀態、items_count、duration）

加上 **bearer auth middleware**：所有 `/api/v1/admin/*` 路由要求 `Authorization: Bearer <ADMIN_TOKEN>`，用 `subtle.ConstantTimeCompare` 避免 timing attack。

最後 **移除 7 個 debug endpoints**：M1/M2/M3a 的 debug 都該退役了，由正式 admin endpoints 取代。

---

## 2. 範圍

### 2.1 In scope

| 路徑 | 內容 |
|---|---|
| `apps/ff14-marketwatch/internal/middleware/` | bearer auth middleware + tests（新建 package；urlshortener `internal/middleware/` 有 ratelimit 示範但不一樣風格） |
| `apps/ff14-marketwatch/internal/handler/admin.go` | 4 個 admin handlers + tests |
| `apps/ff14-marketwatch/internal/service/scraper.go` | `ScraperService`：包 wiki client、universalis client、translation pipeline、scrape_jobs CRUD |
| `apps/ff14-marketwatch/cmd/api/main.go` | 註冊 admin route + middleware、初始化 ScraperService、**移除全部 debug endpoints 與其 handler 函式** |
| `apps/ff14-marketwatch/integration/` | 加 admin endpoint 的 integration tests |

### 2.2 移除清單（**全部 7 個 debug endpoints 從程式碼徹底刪掉**）

| Path | 來源 | 對應的正式 endpoint（M3c 接替） |
|---|---|---|
| `GET /api/v1/debug/universalis` | M1 | （無；正式 dashboard / items API 已涵蓋查詢需求） |
| `GET /api/v1/debug/wiki` | M2 | `POST /api/v1/admin/scrape/wiki` |
| `GET /api/v1/debug/db/health` | M3a | 不再需要；正式 `/health` 與 chi recoverer 已足夠 |
| `POST /api/v1/debug/db/refresh-items` | M3a | `POST /api/v1/admin/scrape/wiki` + `POST /api/v1/admin/sync/translations` |
| `POST /api/v1/debug/db/refresh-prices` | M3a | `POST /api/v1/admin/scrape/prices` |
| `GET /api/v1/debug/db/items` | M3a | `GET /api/v1/items`（M3b 已上線） |
| `GET /api/v1/debug/db/jobs` | M3a | `GET /api/v1/admin/jobs` |

對應的 handler 函式（`debugUniversalisHandler`、`debugWikiHandler`、`debugRefreshItemsHandler` 等）也一併刪除，main.go 變乾淨。

### 2.3 Out of scope（不要做）

- ❌ Scheduler / cron（M4）
- ❌ pg_try_advisory_lock 防重複執行（M4，需要 scheduler 才有意義）
- ❌ Rate limit middleware（production 上線再加）
- ❌ Token rotation / multi-token
- ❌ Audit log（M7 portfolio 加分）
- ❌ OpenAPI spec（M5）
- ❌ 動 urlshortener
- ❌ 動 `packages/httpclient`、`internal/wiki`、`internal/universalis`、`internal/translation`、`internal/db`、`internal/handler/{items,dashboard}.go`（M3b 已穩定）

---

## 3. 設計細節

### 3.1 Bearer auth middleware

新建 `apps/ff14-marketwatch/internal/middleware/auth.go`：

```go
package middleware

import (
    "crypto/subtle"
    "net/http"
    "strings"
)

// RequireBearerToken returns a middleware that rejects requests without a matching
// Bearer token in the Authorization header. Uses constant-time comparison to
// prevent timing attacks.
func RequireBearerToken(token string) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            authHeader := r.Header.Get("Authorization")
            if !strings.HasPrefix(authHeader, "Bearer ") {
                writeUnauthorized(w)
                return
            }
            provided := strings.TrimPrefix(authHeader, "Bearer ")
            if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
                writeUnauthorized(w)
                return
            }
            next.ServeHTTP(w, r)
        })
    }
}

func writeUnauthorized(w http.ResponseWriter) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(http.StatusUnauthorized)
    _, _ = w.Write([]byte(`{"error":"unauthorized"}`))
}
```

注意：
- `subtle.ConstantTimeCompare` 是標準庫 `crypto/subtle`，比一般 `==` 更安全
- 兩種失敗情境（無 Header / Token 不對）都回 401 同一個 message，不洩漏哪一種失敗
- middleware **不要 log token 值**（即使 prefix）；正常請求才 log，失敗請求 chi Logger 中介層會記到 401

### 3.2 ScraperService（`internal/service/scraper.go`）

把三個 client + DB 操作 + scrape_jobs lifecycle 包進一個 service：

```go
package service

import (
    "context"
    "time"

    "github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
    "github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
    "github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
    "github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
)

type ScraperService struct {
    q             *db.Queries
    wikiClient    *wiki.Client
    uniClient     *universalis.Client
    tcURL         string
    enURL         string
    transFetcher  *translation.Fetcher
    targetWorld   string  // "陸行鳥"，固定 DC 層級
}

func NewScraperService(...) *ScraperService { ... }

// 三個方法都遵循同樣 pattern：
//   1. CreateScrapeJob → job_id
//   2. defer FinishScrapeJob（失敗時 status="failed" + error message；成功時 status="success" + items_count）
//   3. 跑實際邏輯
//   4. 回傳 summary struct

type WikiScrapeResult struct {
    JobID         int64
    ItemsUpserted int
    Duration      time.Duration
}

func (s *ScraperService) ScrapeWiki(ctx context.Context) (*WikiScrapeResult, error) {
    started := time.Now()
    jobID, err := s.q.CreateScrapeJob(ctx, "wiki_items")
    if err != nil { return nil, err }

    var (
        items []wiki.Item
        scrapeErr error
        finalStatus = "success"
        finalErrMsg string
    )
    defer func() {
        _ = s.q.FinishScrapeJob(ctx, db.FinishScrapeJobParams{
            ID: jobID, Status: finalStatus,
            ItemsCount: int32Null(int32(len(items))),
            Error: stringNull(finalErrMsg),
        })
    }()

    items, scrapeErr = s.wikiClient.FetchAllItems(ctx)
    if scrapeErr != nil {
        finalStatus, finalErrMsg = "failed", scrapeErr.Error()
        return nil, scrapeErr
    }

    upserted := 0
    for _, item := range items {
        if err := s.q.UpsertItem(ctx, db.UpsertItemParams{
            ID: int64(item.ItemID),
            NameCn: item.NameZH,
            Level: int32(item.Level),
            Job: item.Job,
            Category: item.Category,
        }); err != nil {
            finalStatus, finalErrMsg = "failed", err.Error()
            return nil, err
        }
        upserted++
    }

    return &WikiScrapeResult{
        JobID: jobID,
        ItemsUpserted: upserted,
        Duration: time.Since(started),
    }, nil
}

type PriceScrapeResult struct {
    JobID              int64
    ItemsProcessed     int
    SnapshotsInserted  int
    Duration           time.Duration
}

// ScrapePrices 對 DC 層級「陸行鳥」一次拉所有 items 的價格，不收任何 params。
func (s *ScraperService) ScrapePrices(ctx context.Context) (*PriceScrapeResult, error) {
    // 1. CreateScrapeJob("universalis_prices")
    // 2. q.ListAllItems → items, 收集 IDs
    // 3. uniClient.FetchMulti(s.targetWorld, ids) → map[int]*CurrentResponse
    // 4. for each (item_id, resp): InsertMarketSnapshot
    // 5. FinishScrapeJob
}

type TranslationSyncResult struct {
    JobID       int64
    ItemsUpdated int
    MissingTC   int
    MissingEN   int
    Duration    time.Duration
}

func (s *ScraperService) SyncTranslations(ctx context.Context) (*TranslationSyncResult, error) {
    // 1. CreateScrapeJob("translations")
    // 2. translation.FetchAndSync(ctx, s.q, s.transFetcher, s.tcURL, s.enURL)
    // 3. FinishScrapeJob
}
```

**重要**：三個方法都用 `defer` 確保 `FinishScrapeJob` 一定被叫到（即使 panic / error 中途）。否則 scrape_jobs 會有 dangling `status="running"` 的孤兒 row。

**helper**：service 內加 `int32Null`、`stringNull` 把 Go primitive 轉成 `sql.NullInt32` / `sql.NullString`（M3b 既有的 helper 不夠用，可放新檔 `internal/service/nullhelpers.go`）。

### 3.3 Admin handler（`internal/handler/admin.go`）

```go
package handler

import (
    "encoding/json"
    "net/http"
    "strconv"

    "github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
    "github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
)

type AdminHandler struct {
    scraper *service.ScraperService
    q       *db.Queries
}

func NewAdminHandler(s *service.ScraperService, q *db.Queries) *AdminHandler { ... }

// POST /api/v1/admin/scrape/wiki
func (h *AdminHandler) ScrapeWiki(w http.ResponseWriter, r *http.Request) {
    result, err := h.scraper.ScrapeWiki(r.Context())
    if err != nil {
        writeError(w, http.StatusBadGateway, "scrape failed: " + err.Error())
        return
    }
    writeJSON(w, http.StatusOK, map[string]any{
        "job_id":          result.JobID,
        "status":          "success",
        "items_upserted":  result.ItemsUpserted,
        "duration_seconds": result.Duration.Seconds(),
    })
}

// POST /api/v1/admin/scrape/prices 與 POST /api/v1/admin/sync/translations 比照辦理
// GET /api/v1/admin/jobs：q.ListRecentScrapeJobs(limit)
```

`ListJobs` 接受 `?limit=20`（default 20, max 100）：
```go
func (h *AdminHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
    limit := int32(20)
    if s := r.URL.Query().Get("limit"); s != "" {
        n, err := strconv.Atoi(s)
        if err != nil || n < 1 || n > 100 {
            writeError(w, http.StatusBadRequest, "invalid limit (1-100)")
            return
        }
        limit = int32(n)
    }
    jobs, err := h.q.ListRecentScrapeJobs(r.Context(), limit)
    // ... encode
}
```

### 3.4 main.go 路由註冊

```go
// 既有 public routes 不動
r.Route("/api/v1", func(r chi.Router) {
    r.Route("/items", func(r chi.Router) { ... })  // M3b
    r.Get("/dashboard", dashboardHandler.Get)       // M3b

    // 新增 admin sub-router with bearer auth
    r.Route("/admin", func(r chi.Router) {
        r.Use(appMiddleware.RequireBearerToken(cfg.AdminToken))
        r.Post("/scrape/wiki", adminHandler.ScrapeWiki)
        r.Post("/scrape/prices", adminHandler.ScrapePrices)
        r.Post("/sync/translations", adminHandler.SyncTranslations)
        r.Get("/jobs", adminHandler.ListJobs)
    })
})

// 移除所有 r.Get("/debug/...") 與 r.Post("/debug/...") 註冊
// 對應 handler 函式也從 main.go 刪掉
```

### 3.5 Response shapes 總覽

**POST /api/v1/admin/scrape/wiki**
```json
{ "job_id": 42, "status": "success", "items_upserted": 1962, "duration_seconds": 25.3 }
```

**POST /api/v1/admin/scrape/prices**
```json
{ "job_id": 43, "status": "success", "items_processed": 1960, "snapshots_inserted": 1960, "duration_seconds": 8.2 }
```

**POST /api/v1/admin/sync/translations**
```json
{ "job_id": 44, "status": "success", "items_updated": 1960, "missing_tc": 0, "missing_en": 0, "duration_seconds": 6.1 }
```

**GET /api/v1/admin/jobs?limit=20**
```json
{
  "jobs": [
    {
      "id": 44,
      "job_type": "translations",
      "status": "success",
      "items_count": 1960,
      "started_at": "2026-06-15T...",
      "finished_at": "2026-06-15T...",
      "error": null
    }
  ],
  "total": 1
}
```

**錯誤格式**：與 M3b 一致 `{"error":"..."}`。
- `401` 認證失敗
- `400` 參數錯（limit 超範圍）
- `502` 上游 scrape 失敗（wiki / universalis / CSV）
- `500` DB 寫入失敗

### 3.6 測試策略

| 層級 | 工具 | 重點 |
|---|---|---|
| Middleware unit | httptest + 假 `next` handler | 無 Header → 401；錯 token → 401；正確 token → 通過、`next` 被呼叫 |
| Service unit | mock wiki/universalis client + 真實 `*db.Queries`（integration tag） | scrape_jobs lifecycle（start/finish/failed 路徑都被覆蓋）；defer FinishScrapeJob 確實執行 |
| Handler unit | httptest + 真實 service | 200 happy path、502 upstream fail、scrape_jobs row 真的被建立 |
| Integration | 既有 `integration/` 加新檔 `admin_api_test.go` | 4 endpoints × 認證 + happy path + 邊界 |

**Coverage 目標**：middleware ≥ 90%（小 package，容易達到）；admin handler+service 合計 ≥ 75%。

---

## 4. 執行步驟

### Step 1 — branch

```bash
git checkout main && git pull
git checkout -b feat/m3c-admin-api
```

### Step 2 — Bearer auth middleware + tests

新建 `internal/middleware/auth.go` 與 `auth_test.go`。先 RED：寫 4 個 test case（missing header / wrong format / wrong token / correct token）→ 寫 middleware 通過所有 test。

commit：`feat(middleware): add bearer auth with constant-time compare`

### Step 3 — ScraperService

新建 `internal/service/scraper.go`，依序實作 `ScrapeWiki`、`ScrapePrices`、`SyncTranslations`。每個方法用 `defer FinishScrapeJob` 確保收尾。同步寫 unit test（mock client + 真實 DB integration tag）。

commit：`feat(service): add ScraperService for wiki/prices/translations admin operations`

⚠️ Context checkpoint：到這裡是 M3c 一半。建議考慮 `/compact` 後再進 Step 4。

### Step 4 — Admin handler + 路由註冊

新建 `internal/handler/admin.go`，4 個 handler。在 main.go 加 admin sub-router 與 middleware。**先不要刪 debug endpoints**，這一步只新增。

驗證：`make dev-up` 後本機測：
```bash
# 沒帶 token → 401
curl -i -X POST http://localhost:8081/api/v1/admin/scrape/wiki

# 帶錯 token → 401
curl -i -X POST -H "Authorization: Bearer wrong" http://localhost:8081/api/v1/admin/scrape/wiki

# 帶正確 token → 200
curl -i -X POST -H "Authorization: Bearer dev-admin-token" http://localhost:8081/api/v1/admin/scrape/wiki
```

commit：`feat(handler): add admin scrape/sync/jobs endpoints with bearer auth`

### Step 5 — 移除 debug endpoints

從 main.go 刪掉：
- 所有 `r.Get("/debug/...")` / `r.Post("/debug/...")` 註冊（共 7 個）
- 對應的 handler 函式定義（`debugUniversalisHandler`、`debugWikiHandler`、`debugRefreshItemsHandler`、`debugRefreshPricesHandler`、`debugDBHealthHandler`、`debugListItemsHandler`、`debugListJobsHandler`）

如果這些 handler 還在引用 `wc`、`uc`、`q` 之類變數，刪除 handler 後也要確認 main.go 沒留下未使用變數（`go build` 會抓到，順手清掉）。

驗證：所有舊 debug URL curl 都回 404。

commit：`refactor: remove M1/M2/M3a debug endpoints (superseded by admin API)`

### Step 6 — Integration tests

`apps/ff14-marketwatch/integration/admin_api_test.go`：

至少 8 個 test：
- 4 個認證測試（每個 admin endpoint × 沒 token 都 401）
- 4 個 happy path（每個 admin endpoint × 帶正確 token 跑通）

重點 happy path 是 ScrapeWiki + SyncTranslations + ListJobs 三個串接（先 scrape 再 sync 再看 jobs）：
```go
func TestAdminFlow_ScrapeThenSyncThenListJobs(t *testing.T) {
    // POST /admin/scrape/wiki → 200, items_upserted >= 1900
    // POST /admin/sync/translations → 200, items_updated >= 1900
    // GET /admin/jobs?limit=5 → 2 筆，最新一筆 type=translations
}
```

⚠️ ScrapePrices integration test 會打真實 Universalis API（M3a integration test 已經這樣做）。如果跑得慢或不穩，加 `t.Skip("network test; manual only")` 標籤，留給手動驗證。

commit：`test(ff14): add integration tests for admin endpoints`

### Step 7 — 本機 end-to-end 驗證

```bash
make build && make test && make lint
make dev-up
sleep 10

ADMIN_TOKEN="dev-admin-token"

# 1. 沒 token
curl -i -X POST http://localhost:8081/api/v1/admin/scrape/wiki
# 預期: 401

# 2. 全套 admin flow
curl -X POST -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8081/api/v1/admin/scrape/wiki | jq
curl -X POST -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8081/api/v1/admin/sync/translations | jq
curl -X POST -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8081/api/v1/admin/scrape/prices | jq
curl -H "Authorization: Bearer $ADMIN_TOKEN" "http://localhost:8081/api/v1/admin/jobs?limit=10" | jq

# 3. 公開 endpoints 還是工作（M3b 的）
curl "http://localhost:8081/api/v1/items?limit=5" | jq
curl "http://localhost:8081/api/v1/dashboard?limit=5" | jq

# 4. debug endpoints 都消失
curl -i http://localhost:8081/api/v1/debug/db/items
# 預期: 404
curl -i http://localhost:8081/api/v1/debug/universalis
# 預期: 404
# ...全部 7 個都試一遍

make dev-down
```

### Step 8 — push + PR

```bash
git push -u origin HEAD
gh pr create --fill --base main \
  --title "feat: M3c admin endpoints + bearer auth + remove debug"
```

PR description 必填 §5 acceptance criteria + 偏離 brief 的決策 + 建議回填 CLAUDE.md 的事項，全文貼回對話。

不要自己 merge。

---

## 5. Acceptance Criteria

### 5.1 Bearer auth middleware
- [ ] `internal/middleware/auth.go` 存在，導出 `RequireBearerToken`
- [ ] 用 `crypto/subtle.ConstantTimeCompare`，**不是** `==`
- [ ] 失敗回 `401` + `{"error":"unauthorized"}`（無 header、錯 prefix、錯 token 三種情境統一）
- [ ] coverage ≥ 90%

### 5.2 Admin endpoints
- [ ] `POST /api/v1/admin/scrape/wiki` 200 + summary（job_id、items_upserted、duration）
- [ ] `POST /api/v1/admin/scrape/prices` 200 + summary（job_id、snapshots_inserted、duration）
- [ ] `POST /api/v1/admin/sync/translations` 200 + summary（job_id、items_updated、missing_tc、missing_en、duration）
- [ ] `GET /api/v1/admin/jobs?limit=20` 200 + jobs array
- [ ] 每個都需要 valid token；無 token / 錯 token 都 401
- [ ] `?limit` 超範圍（< 1 或 > 100）回 400

### 5.3 scrape_jobs 生命週期
- [ ] 每個 admin scrape POST 後 DB 都有對應 row：status="success"、items_count > 0、started_at 與 finished_at 都 set
- [ ] 模擬 scrape 失敗（例如 Mock client 回 error）時，scrape_jobs row 是 status="failed" + error message 非空（**不是 "running"**）

### 5.4 Debug endpoints 全部移除
- [ ] main.go 沒有 `r.Get("/debug/...")` 或 `r.Post("/debug/...")` 任何註冊
- [ ] `debugUniversalisHandler`、`debugWikiHandler`、`debugRefreshItemsHandler` 等函式從程式碼徹底消失
- [ ] 全部 7 個 debug URL curl 都回 404
- [ ] `make build` 過、無未使用變數警告

### 5.5 編譯與測試
- [ ] `make build` exit 0
- [ ] `make test` 全綠（含 `-tags integration`）
- [ ] `make lint` 無錯
- [ ] middleware coverage ≥ 90%
- [ ] handler + scraper service 合計 coverage ≥ 75%
- [ ] 至少 8 個 integration tests（每個 admin endpoint × 認證 + happy path）

### 5.6 文件與 PR
- [ ] M3b PR review 提到的 2 個漏網 ROI 字眼（plan §7 line 95 與 §11 line 453）順手修
- [ ] M3b PR 留下的 4 個建議回填 CLAUDE.md 的事項加進去（go get workspace、sqlc NUMERIC、chi CORS、RealIP deprecated）
- [ ] 本 PR 額外發現的事項也列出
- [ ] PR description 全文貼回對話

---

## 6. 不要做（重申）

- ❌ Scheduler / cron（M4）
- ❌ pg_try_advisory_lock
- ❌ Token rotation / multi-token
- ❌ Audit log（M7）
- ❌ 動 M3b 的 items / dashboard handler 或 service
- ❌ 動 packages/httpclient、internal/wiki/universalis/translation/db
- ❌ 動 urlshortener
- ❌ 直接 push main / 自己 merge PR

---

## 7. 風險與升級時機

| 訊號 | 處理 |
|---|---|
| `subtle.ConstantTimeCompare` 對長度不同的 byte slice 仍走完整比對；但 token 長度不同會直接返回 0（不等） | 沒問題，這是預期行為 |
| scrape 跑超過 60 秒超過 Timeout middleware 限制 | 把 admin routes 的 Timeout 調高（用 `chiMiddleware.Timeout(5*time.Minute)` 套 admin sub-router） |
| Universalis 真實 API 在 integration test 不穩 | 加 `t.Skip` 留給手動驗證；或寫成 httptest mock |
| 移除 debug handler 後 main.go 有 unused imports | go build 會抓到，順手清 |
| `go get` 加新 dep 後 Docker 又炸 | CLAUDE.md「Go 開發踩坑備忘」第 2 項 + M3b 累積的「go get workspace mode」：`cd apps/ff14-marketwatch && go mod tidy` 再 push |
| Context 用量超過 75% | Step 3/4 之間天然 checkpoint，commit + 考慮 `/compact` |
| 工時超過 10h（1.5x 預估上限） | 暫停回報；可能要把「移除 debug endpoints」拆 follow-up PR |

---

## 8. 完成後請回報

PR description + 對話最終訊息包含：

1. PR URL
2. **PR description 全文**（CLAUDE.md SOP）
3. §5 acceptance criteria 結果（貼 curl 輸出與測試摘要）
4. 任何偏離 brief 的決策與理由
5. **建議回填 CLAUDE.md 的事項清單**
6. v1 完成後的下一步建議（M4 scheduler? 或 M5 frontend?）
