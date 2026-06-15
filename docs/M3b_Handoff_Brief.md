# M3b Hand-off Brief: chi Router + Service Layer + Query API

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付一支 `feat/m3b-query-api` PR，CI 全綠、§5 驗收條件全部 ✓ + PR description 全文貼回對話。

---

## 0. 先讀這些再開始

你是新 session（`/clear` 過），跨階段知識在檔案裡。動工前**至少**讀完：

1. `CLAUDE.md` — 執行環境、PR workflow、技術棧、**「給 Claude 的協作規範 → 工具選用」**（不用 Python）、**「Go 開發踩坑備忘」**（4 個 sharp edge）
2. `docs/FF14_MarketWatch_Plan.md` §7（API 設計）— 整體 endpoint 規劃
3. `docs/Journal.md` — 各 M-stage 累積學習
4. `apps/urlshortener/` 全套 — **這是 reference implementation**：
   - `cmd/api/main.go` — chi router 與 middleware stack 怎麼組
   - `internal/handler/` — handler 結構、httptest 寫法、mock pattern
   - `internal/service/` — service 層怎麼包 queries（不要過度抽象）
   - `internal/apperrors/` — error type 風格
   - `internal/middleware/` — rate limit 之類自訂 middleware（M3b 用不到，但看風格）
5. `apps/ff14-marketwatch/internal/db/` — sqlc 生成的 Queries 與 models（M3b 會加新 query）
6. `apps/ff14-marketwatch/cmd/api/main.go` — 目前的 mux 結構，M3b 改成 chi
7. `apps/ff14-marketwatch/internal/wiki/jobs.go` — `JobLocalesByCode`，dashboard 顯示繁中職業名會用到

---

## 1. 目標

讓 `ff14-marketwatch` 對外提供 **4 個公開 query endpoints**：

1. `GET /api/v1/items` — 列表，支援 cursor pagination + 多種 filter
2. `GET /api/v1/items/{id}` — 單一物品詳情 + 最新 market data
3. `GET /api/v1/items/{id}/history` — 該物品在指定 world 的歷史價格快照
4. `GET /api/v1/dashboard` — 市場營業額排行榜（NQ 與 HQ 兩條路徑各算 `min_price × velocity`；**不是真實 ROI**，未含製作成本，v1.x 才會加 recipe-based cost）

把目前 `http.NewServeMux` 換成 `chi`，建立完整 middleware stack（logger、recoverer、request ID、CORS），加入 service 層作為 handler 與 sqlc Queries 之間的抽象。

**M3b 不做**：admin endpoints、bearer auth、移除 debug endpoints —— 那是 M3c。

---

## 2. 範圍

### 2.1 In scope

| 路徑 | 內容 |
|---|---|
| `apps/ff14-marketwatch/cmd/api/main.go` | 換 chi router + middleware stack，保留所有現有 debug endpoints 不動 |
| `apps/ff14-marketwatch/internal/handler/` | 4 個 query endpoint 的 handler + tests |
| `apps/ff14-marketwatch/internal/service/` | `ItemService` 與 `DashboardService`（包 sqlc Queries） |
| `apps/ff14-marketwatch/internal/apperrors/` | error type 定義（鏡像 urlshortener） |
| `apps/ff14-marketwatch/internal/db/query/items.sql` | 新增 `ListItemsFiltered`（cursor + filter） |
| `apps/ff14-marketwatch/internal/db/query/market_snapshots.sql` | 新增 `ListMarketHistoryForItem`、`GetDashboardRevenue` |
| `apps/ff14-marketwatch/go.mod` | 加 `github.com/go-chi/chi/v5`（M0 就已預留但沒拉）、`github.com/go-chi/cors` |
| `docs/FF14_MarketWatch_Plan.md` | §1 / §7 / §13 修正「ROI vs 營業額」術語、加入 v1.x recipe cost 路線（PR 第一個 commit，獨立於程式碼變動） |

### 2.2 Out of scope（不要做）

- ❌ Admin endpoints（`/admin/scrape/*`、`/admin/sync/*`、`/admin/jobs`）—— M3c
- ❌ Bearer auth middleware —— M3c
- ❌ 移除既有 M1/M2/M3a debug endpoints —— M3c（M3b 全保留，避免一次改太多 review 不動）
- ❌ Rate limit middleware（M3b 不需要，未來上 production 再加）
- ❌ OpenAPI spec —— M5
- ❌ 動 urlshortener
- ❌ 動 `packages/httpclient`、`internal/wiki`、`internal/universalis`、`internal/translation`（除非真的需要小修）

---

## 3. 設計細節

### 3.1 chi router 結構與 middleware stack

```go
r := chi.NewRouter()

// Global middleware (apply to all routes)
r.Use(chiMiddleware.RequestID)
r.Use(chiMiddleware.RealIP)
r.Use(chiMiddleware.Logger)         // chi 內建：method、path、status、latency
r.Use(chiMiddleware.Recoverer)      // panic → 500，不讓 server crash
r.Use(chiMiddleware.Timeout(60 * time.Second))

// CORS — frontend dev 在不同 port，本機 dev 用得到
r.Use(cors.Handler(cors.Options{
    AllowedOrigins:   []string{"http://localhost:3000", "http://localhost:5173"},
    AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
    AllowedHeaders:   []string{"Authorization", "Content-Type"},
    AllowCredentials: false,
    MaxAge:           300,
}))

// Health（不歸 /api 下，方便 liveness probe）
r.Get("/health", healthHandler)

// API v1
r.Route("/api/v1", func(r chi.Router) {
    r.Route("/items", func(r chi.Router) {
        r.Get("/", itemsHandler.List)            // GET /api/v1/items
        r.Get("/{id}", itemsHandler.Get)         // GET /api/v1/items/{id}
        r.Get("/{id}/history", itemsHandler.History)
    })
    r.Get("/dashboard", dashboardHandler.Get)
    
    // 既有 debug endpoints 保留（M3c 才移除）
    r.Get("/debug/universalis", debugUniversalisHandler(uc))
    r.Get("/debug/wiki", debugWikiHandler(wc))
    r.Get("/debug/db/health", debugDBHealthHandler(pool))
    r.Post("/debug/db/refresh-items", debugRefreshItemsHandler(svc))
    r.Post("/debug/db/refresh-prices", debugRefreshPricesHandler(svc))
    r.Get("/debug/db/items", debugListItemsHandler(q))
    r.Get("/debug/db/jobs", debugListJobsHandler(q))
})
```

### 3.2 Service 層（鏡像 urlshortener，不要過度抽象）

`internal/service/items.go`：
```go
package service

type ItemService struct {
    q *db.Queries
}

func NewItemService(q *db.Queries) *ItemService {
    return &ItemService{q: q}
}

// ListParams 是 query string 解析後的結構
type ListParams struct {
    Job          *string  // optional filter
    MinLevel     *int32
    MaxLevel     *int32
    Category     *string
    NameContains *string
    Limit        int32    // default 50, max 200
    Cursor       *int64   // 解析自 base64 token
}

type ListResult struct {
    Items      []db.Item
    NextCursor *int64  // nil 代表沒下一頁
}

func (s *ItemService) List(ctx context.Context, p ListParams) (*ListResult, error) {
    rows, err := s.q.ListItemsFiltered(ctx, db.ListItemsFilteredParams{...})
    // 拿 limit+1 筆來判斷是否有下一頁
    // 截掉第 limit+1 筆並把它的 id 當 next_cursor
    ...
}

func (s *ItemService) Get(ctx context.Context, id int64) (*ItemDetail, error) { ... }
func (s *ItemService) History(ctx context.Context, id int64, world string, days int) (*ItemHistory, error) { ... }
```

`internal/service/dashboard.go`：
```go
type DashboardService struct {
    q *db.Queries
}

type DashboardParams struct {
    World string  // required, default 陸行鳥
    Job   *string
    Limit int32
}

type DashboardItem struct {
    Item           db.Item
    MinPriceNq     pgtype.Int4
    MinPriceHq     pgtype.Int4
    NqSaleVelocity pgtype.Numeric
    HqSaleVelocity pgtype.Numeric
    RevenueNq      float64
    RevenueHq      float64
    RevenueMax     float64  // 用於排序
}

func (s *DashboardService) Get(ctx context.Context, p DashboardParams) ([]DashboardItem, error) { ... }
```

**不為了 testability 抽 interface**（urlshortener 也沒抽）。Handler 直接接 `*ItemService` / `*DashboardService`。如果未來真的要 mock，再用 CLAUDE.md「Go 開發踩坑備忘」介紹的 ItemUpdater pattern 抽小 interface。

### 3.3 Cursor pagination encoding

Cursor 是 opaque token，內部編碼：

```go
// internal/handler/cursor.go
type cursorPayload struct {
    ID int64 `json:"id"`
}

func encodeCursor(id int64) string {
    b, _ := json.Marshal(cursorPayload{ID: id})
    return base64.URLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (int64, error) {
    if s == "" { return 0, nil }
    b, err := base64.URLEncoding.DecodeString(s)
    if err != nil { return 0, fmt.Errorf("invalid cursor: %w", err) }
    var p cursorPayload
    if err := json.Unmarshal(b, &p); err != nil { return 0, fmt.Errorf("invalid cursor: %w", err) }
    return p.ID, nil
}
```

未來如果排序欄位改變，把 cursorPayload 加欄位即可（向前相容：舊 cursor 仍能 decode）。

### 3.4 4 個 endpoint 的 spec

#### 3.4.1 GET /api/v1/items

**Query params**（全部 optional）：

| 參數 | 型別 | 預設 | 說明 |
|---|---|---|---|
| `job` | string | — | `CRP` / `BSM` / `ARM` / `GSM` / `LTW` / `WVR` / `ALC` / `CUL` |
| `minLevel` | int | — | 等級下限 |
| `maxLevel` | int | — | 等級上限 |
| `category` | string | — | `軍需品`（v1 只有這一種） |
| `nameContains` | string | — | name_cn 或 name_tc ILIKE 模糊搜尋 |
| `limit` | int | 50 | max 200 |
| `cursor` | string | — | base64-encoded opaque token |

**Response 200**：
```json
{
  "items": [
    {
      "id": 1234,
      "name_cn": "...",
      "name_tc": "...",
      "name_en": "...",
      "level": 80,
      "job": "CRP",
      "category": "軍需品"
    }
  ],
  "next_cursor": "eyJpZCI6MTI4NH0",
  "total_returned": 50
}
```

`next_cursor` 為 `null` 代表沒下一頁。

**Errors**:
- `400` invalid limit（非數字 / < 1 / > 200）→ `{"error":"invalid limit"}`
- `400` invalid cursor → `{"error":"invalid cursor"}`
- `500` DB error → `{"error":"internal error"}`

#### 3.4.2 GET /api/v1/items/{id}

**Path param**: `id` (int64)

**Query params**: `?world=陸行鳥`（optional，預設 `陸行鳥`）

**Response 200**：
```json
{
  "item": {"id": 1234, "name_cn": "...", "name_tc": "...", "name_en": "...", "level": 80, "job": "CRP", "category": "軍需品"},
  "latest_market": {
    "world_or_dc": "陸行鳥",
    "min_price_nq": 100,
    "min_price_hq": 200,
    "current_avg_price": 150.50,
    "regular_sale_velocity": 5.5,
    "units_for_sale": 30,
    "units_sold": 50,
    "fetched_at": "2026-06-15T10:30:00Z"
  }
}
```

`latest_market` 為 `null` 代表該 item 在指定 world 沒有市場資料。

**Errors**:
- `400` invalid id → `{"error":"invalid id"}`
- `404` item not found → `{"error":"item not found"}`

#### 3.4.3 GET /api/v1/items/{id}/history

**Query params**:
- `world` (string, default `陸行鳥`)
- `days` (int, default 7, max 90)

**Response 200**：
```json
{
  "item_id": 1234,
  "world_or_dc": "陸行鳥",
  "days": 7,
  "snapshots": [
    {
      "min_price_nq": 100,
      "min_price_hq": 200,
      "regular_sale_velocity": 5.5,
      "fetched_at": "2026-06-15T10:30:00Z"
    },
    {
      "min_price_nq": 95,
      ...
      "fetched_at": "2026-06-14T22:00:00Z"
    }
  ],
  "total": 2
}
```

按 `fetched_at DESC` 排序。

#### 3.4.4 GET /api/v1/dashboard

**Query params**:
- `world` (string, default `陸行鳥`)
- `job` (string, optional)
- `limit` (int, default 50, max 200)

**公式（v1：營業額，不是 ROI）**：

```
revenue_nq  = min_price_nq × nq_sale_velocity   // 賣 NQ 的單日營業額
revenue_hq  = min_price_hq × hq_sale_velocity   // 賣 HQ 的單日營業額
revenue_max = MAX(revenue_nq, revenue_hq)        // 兩條路徑取較高者，用於排序
```

⚠️ **這不是真實 ROI**，僅是「售價 × 銷量」的單日營業額，**未扣除製作成本**。v1.x 才會加入 Recipe 與素材成本以計算真實 ROI。response 含 `notes` 欄位明示這個限制，避免使用者誤解。

**Response 200**：
```json
{
  "world_or_dc": "陸行鳥",
  "items": [
    {
      "id": 1234,
      "name_tc": "...",
      "name_cn": "...",
      "level": 80,
      "job": "CRP",
      "job_name_tc": "刻木匠",
      "min_price_nq": 1000,
      "min_price_hq": 1300,
      "nq_sale_velocity": 10.5,
      "hq_sale_velocity": 3.2,
      "revenue_nq": 10500,
      "revenue_hq": 4160,
      "revenue_max": 10500
    }
  ],
  "total": 50,
  "calculated_at": "2026-06-15T10:35:00Z",
  "notes": "revenue 為售價 × 銷量的單日營業額，未扣除製作成本。v1.x 預計加入 Recipe + 素材成本以計算真實 ROI。"
}
```

排序：`revenue_max DESC`，再以 `id ASC` 作為 tie-breaker。
`job_name_tc` 由 handler 用 `wiki.JobNameTC(item.Job)` 補上（dashboard 是面向玩家的，需要顯示繁中職業名）。

只列有 market data 的 item（INNER JOIN with `latest_market`），且 `min_price_nq > 0 OR min_price_hq > 0`（兩條路徑至少一條有資料）。

### 3.5 sqlc 新增 queries

`internal/db/query/items.sql` 新增：

```sql
-- name: ListItemsFiltered :many
SELECT * FROM items
WHERE
    (sqlc.narg('job')::text IS NULL OR job = sqlc.narg('job')) AND
    (sqlc.narg('min_level')::int IS NULL OR level >= sqlc.narg('min_level')) AND
    (sqlc.narg('max_level')::int IS NULL OR level <= sqlc.narg('max_level')) AND
    (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')) AND
    (sqlc.narg('name_contains')::text IS NULL OR name_cn ILIKE '%' || sqlc.narg('name_contains') || '%' OR name_tc ILIKE '%' || sqlc.narg('name_contains') || '%') AND
    (sqlc.narg('after_id')::bigint IS NULL OR id > sqlc.narg('after_id'))
ORDER BY id
LIMIT sqlc.arg('limit_plus_one');
```

說明：
- `sqlc.narg()` 是 nullable arg，產出 `pgtype.Text` / `pgtype.Int4` / `pgtype.Int8` 等型別
- `limit_plus_one` 是 service 層傳進來的 `limit + 1`，用第 N+1 筆判斷是否有 next page
- ILIKE 用 PostgreSQL 不分大小寫比對；中文無大小寫但 ILIKE 不會炸

`internal/db/query/market_snapshots.sql` 新增：

```sql
-- name: ListMarketHistoryForItem :many
SELECT * FROM market_snapshots
WHERE item_id = $1 AND world_or_dc = $2
  AND fetched_at >= NOW() - ($3::int || ' days')::interval
ORDER BY fetched_at DESC;

-- name: GetDashboardRevenue :many
SELECT
    i.id, i.name_cn, i.name_tc, i.name_en, i.level, i.job, i.category,
    lm.min_price_nq, lm.min_price_hq,
    lm.nq_sale_velocity, lm.hq_sale_velocity,
    (COALESCE(lm.min_price_nq, 0)::numeric * COALESCE(lm.nq_sale_velocity, 0)) AS revenue_nq,
    (COALESCE(lm.min_price_hq, 0)::numeric * COALESCE(lm.hq_sale_velocity, 0)) AS revenue_hq,
    GREATEST(
        COALESCE(lm.min_price_nq, 0)::numeric * COALESCE(lm.nq_sale_velocity, 0),
        COALESCE(lm.min_price_hq, 0)::numeric * COALESCE(lm.hq_sale_velocity, 0)
    ) AS revenue_max
FROM items i
INNER JOIN latest_market lm ON lm.item_id = i.id
WHERE lm.world_or_dc = $1
  AND (sqlc.narg('job')::text IS NULL OR i.job = sqlc.narg('job'))
  AND (COALESCE(lm.min_price_nq, 0) > 0 OR COALESCE(lm.min_price_hq, 0) > 0)
ORDER BY revenue_max DESC, i.id ASC
LIMIT $2;
```

`COALESCE(..., 0)` 處理 nullable 欄位；`GREATEST` 是 PostgreSQL 內建取兩數較大者。
排序欄位 `revenue_max` 在 SELECT 中用 column alias 在 ORDER BY 引用是 PG 慣用法。

跑 `sqlc generate`，commit 生成檔。

### 3.6 Error response format

統一格式：

```go
// internal/handler/errors.go
type errorResponse struct {
    Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    _ = json.NewEncoder(w).Encode(errorResponse{Error: msg})
}
```

慣例 status code：
- `400` 參數錯（cursor invalid、limit 超範圍、id 非數字）
- `404` 找不到 resource
- `500` server 內部錯（包含 DB 錯誤、JSON encoding 失敗）
- 不用 `403` / `401`（沒 auth，那是 M3c）

### 3.7 測試策略

| 層級 | 工具 | 目標覆蓋 |
|---|---|---|
| Handler unit | `httptest` + 真實 service（不 mock） | 每個 endpoint 至少：happy path、400 各種 invalid input、404、edge case（empty filter、limit boundary、cursor pagination 接續） |
| Service unit | 直接呼叫 service 方法 + 真實 `*db.Queries`（用 integration tag） | 計算邏輯（cursor encoding、limit+1 判斷下一頁）、revenue 算式正確（NQ/HQ/MAX 三個欄位都有值） |
| Integration | 既有 `apps/ff14-marketwatch/integration/`（build tag `integration`） | 加 4 個新 endpoint 的 end-to-end test |

**為什麼 handler test 不 mock service**：
- urlshortener 就沒 mock，是用真實 service + httptest
- 簡化結構，不需要為了 mock 抽 interface
- 速度仍快（service 跟 DB queries 都是輕量 in-memory 操作，handler test 用 fixture DB）

**目標 coverage**：handler 與 service 合計 ≥ 75%。

---

## 4. 執行步驟

### Step 1 — branch + plan 文件修正

```bash
git checkout main && git pull
git checkout -b feat/m3b-query-api
```

修正 `docs/FF14_MarketWatch_Plan.md` 三處（這是 PR 第一個 commit，獨立於程式碼變動）：

**§1「使用情境」**：
- 把「高 ROI」改成「高市場營業額（revenue）」
- 在該段結尾加註：「v1 計算的是售價×銷量的單日營業額，未含製作成本；v1.x 預計加入 Recipe + 素材成本以計算真實 ROI」

**§7 API 設計 dashboard 註解**：
- 把 `# ROI = min_price × regular_sale_velocity` 那行改成 `# revenue = max(min_price_nq × nq_velocity, min_price_hq × hq_velocity); 未含成本，非真實 ROI`

**§13「爬蟲深度延伸」新增第 6 項**：
```markdown
### 13.6 Recipe-based 真實 ROI 計算（v1.x）

v1 dashboard 的 `revenue` 只是售價×銷量的單日營業額，未扣除製作成本，**不是真實 ROI**。v1.x 加入：
- Recipe 爬蟲：從 xivapi/ffxiv-datamining 的 `Recipe.csv` 拉「物品 → 素材」對應
- 新 DB 表 `recipes(item_id, ingredient_id, quantity)`
- 素材成本遞迴計算：對 craftable item，cost = sum(ingredient.min_price × quantity)；ingredient 本身若也是 craftable 就遞迴展開
- 真實 ROI = (sell_price - cost) ÷ cost
- 跟 revenue 並列回給前端

練到：tree traversal、cache memoization、批次價格查詢、跨資料源 join（wiki items × datamining recipes × Universalis prices）。
```

commit：`docs(plan): rename ROI to revenue (v1 limitation); add v1.x recipe-based ROI roadmap`

### Step 2 — 加 chi 依賴 + 把 main.go 換成 chi router

只動 main.go 路由註冊部分，**保留所有 debug endpoints**（用 chi 註冊一樣的 path）。新增 middleware stack（logger、recoverer、CORS）。`/health` 不歸 `/api/v1` 下。

驗證：`make dev-up` 起來後 curl 所有現有 debug endpoints 都還能用 + `/health` 還 OK。

commit：`feat(api): replace http.NewServeMux with chi router and middleware stack`

⚠️ 必跑 `cd apps/ff14-marketwatch && go mod tidy` 之後再 push（避免 M3a 那次 Docker 缺 indirect deps 的問題重演 —— 寫進 CLAUDE.md Go 踩坑備忘了，這裡再提醒）。

### Step 3 — apperrors + handler/cursor helpers

建立 `internal/apperrors/errors.go`（鏡像 urlshortener；簡單 sentinel error 即可：`ErrNotFound`、`ErrInvalidParam`）、`internal/handler/cursor.go`（cursor encode/decode）、`internal/handler/errors.go`（writeError helper）。

commit：`feat(handler): add apperrors and cursor/error helpers`

### Step 4 — sqlc 新 queries + 重新 generate

加 §3.5 三個 query，跑 `sqlc generate`，commit 生成檔。

驗證：`cd apps/ff14-marketwatch && go build ./...` 過。

commit：`feat(db): add ListItemsFiltered, ListMarketHistoryForItem, GetDashboardRevenue queries`

### Step 5 — Service 層

依序寫 `internal/service/items.go`（List / Get / History）、`internal/service/dashboard.go`（Get）。每個函式都附 unit test，用 integration tag（需要真實 DB）。

commit：`feat(service): add ItemService and DashboardService`

⚠️ Context checkpoint：到這裡是 M3b 一半。建議 commit 後考慮 `/compact` 再進 Step 6。

### Step 6 — Handler 層 + 路由註冊

`internal/handler/items.go`、`internal/handler/dashboard.go`。寫 handler 同時寫 handler test（httptest）。把 main.go 的 chi router 加上 `/api/v1/items/*` 與 `/api/v1/dashboard` 路由。

commit（分多個小步驟）：
```
feat(handler): add items List/Get/History handlers
feat(handler): add dashboard handler
test(handler): cover items and dashboard happy paths and 400/404 cases
```

### Step 7 — Integration tests 擴充

`apps/ff14-marketwatch/integration/storage_test.go`（或拆新檔 `api_test.go`）加 4 個 end-to-end test：起服務、塞測試資料、curl endpoint、檢查 JSON 結構。

commit：`test(ff14): add integration tests for query API endpoints`

### Step 8 — 本機 end-to-end 驗證

```bash
make build && make test && make lint
make dev-up
sleep 10

# 1. 先用 debug endpoint 塞資料進 DB
curl -X POST http://localhost:8081/api/v1/debug/db/refresh-items
curl -X POST "http://localhost:8081/api/v1/debug/db/refresh-prices?ids=5057,1234"

# 2. items list（無 filter）
curl -s "http://localhost:8081/api/v1/items?limit=5" | jq

# 3. items list with filter + pagination
curl -s "http://localhost:8081/api/v1/items?job=CRP&minLevel=80&limit=10" | jq
# 拿到 next_cursor 後再打一次
curl -s "http://localhost:8081/api/v1/items?job=CRP&minLevel=80&limit=10&cursor=<NEXT_CURSOR>" | jq

# 4. items detail
curl -s "http://localhost:8081/api/v1/items/1234" | jq

# 5. history
curl -s "http://localhost:8081/api/v1/items/1234/history?days=7" | jq

# 6. dashboard
curl -s "http://localhost:8081/api/v1/dashboard?limit=10" | jq

# 7. 既有 debug endpoints 還 OK
curl -s http://localhost:8081/api/v1/debug/db/health

make dev-down
```

### Step 9 — push + PR

```bash
git push -u origin HEAD
gh pr create --fill --base main \
  --title "feat: M3b chi router, service layer, query API endpoints"
```

PR description 必須包含：
- §5 acceptance criteria 全部 ✓ + 證據（curl 輸出）
- 偏離 brief 的決策
- 建議回填 CLAUDE.md 的事項（**強制必填**）
- **PR description 全文貼回對話**（CLAUDE.md SOP）

不要自己 merge。

---

## 5. Acceptance Criteria

### 5.1 chi router + middleware
- [ ] `cmd/api/main.go` 用 `chi.NewRouter()`，不是 `http.NewServeMux`
- [ ] middleware stack 含 RequestID、RealIP、Logger、Recoverer、Timeout、CORS
- [ ] `/health` 正常回 200
- [ ] 所有既有 debug endpoints 用 chi 重新註冊後仍正常工作（curl 通）
- [ ] CORS preflight：`curl -i -X OPTIONS -H "Origin: http://localhost:3000" http://localhost:8081/api/v1/items` 回 200 含 `Access-Control-Allow-Origin`

### 5.2 sqlc + Service
- [ ] `internal/db/query/items.sql` 含 `ListItemsFiltered`
- [ ] `internal/db/query/market_snapshots.sql` 含 `ListMarketHistoryForItem` 與 `GetDashboardRevenue`
- [ ] `sqlc generate` 重跑 idempotent
- [ ] `internal/service/{items,dashboard}.go` 存在；service 與 handler 都不額外抽 interface

### 5.3 4 個 endpoint 行為
- [ ] `GET /api/v1/items?limit=5` 回 5 筆 + valid `next_cursor`
- [ ] `GET /api/v1/items?cursor=<前一次的 next_cursor>` 繼續往下、不重複也不漏筆
- [ ] `GET /api/v1/items?job=CRP&minLevel=80` 結果都符合 filter
- [ ] `GET /api/v1/items?nameContains=礦` 結果 name_cn 或 name_tc 含「礦」
- [ ] `GET /api/v1/items/{id}` 含 item + latest_market（若有資料）
- [ ] `GET /api/v1/items/{nonexistent_id}` 回 404 + `{"error":"item not found"}`
- [ ] `GET /api/v1/items/{id}/history?days=7` 回 snapshot list（按 fetched_at DESC）
- [ ] `GET /api/v1/dashboard?limit=10` 回 revenue 排行榜，第一筆 `revenue_max` 最高、每筆都含 `revenue_nq` / `revenue_hq` / `revenue_max` 三欄位 + `job_name_tc` + `notes`

### 5.4 Error handling
- [ ] `GET /api/v1/items?limit=999` 回 400 `{"error":"invalid limit"}`
- [ ] `GET /api/v1/items?cursor=garbage` 回 400 `{"error":"invalid cursor"}`
- [ ] `GET /api/v1/items/abc` 回 400（id 非數字）

### 5.5 編譯與測試
- [ ] `make build` exit 0
- [ ] `make test` 全綠（含 `-tags integration`）
- [ ] `make lint` 無錯
- [ ] coverage `internal/handler` + `internal/service` 合計 ≥ 75%
- [ ] 至少 4 個 integration tests（每個新 endpoint 一個）

### 5.6 文件與 PR
- [ ] 既有 docs/M2 / M3a brief 內容**不動**（M3b 不回頭改 plan 文件）
- [ ] 建議回填 CLAUDE.md 的事項列在 PR description
- [ ] PR description 全文已貼回對話

---

## 6. 不要做（重申）

- ❌ Admin endpoints / bearer auth（M3c）
- ❌ 移除 M1/M2/M3a debug endpoints（M3c）
- ❌ Rate limit middleware
- ❌ OpenAPI spec（M5）
- ❌ Service / Handler 抽 interface for mock（urlshortener 也沒抽，過度設計）
- ❌ 動 urlshortener
- ❌ 直接 push main / 自己 merge PR

---

## 7. 風險與升級時機

| 訊號 | 處理 |
|---|---|
| sqlc `narg` 在 v5.x 生成的型別跟預期不同 | 看 generated code 用真實型別，service 層型別跟著對齊 |
| chi 跟既有 mux 的 handler signature 不相容 | chi handler 就是標準 `http.HandlerFunc`，相容；遇到問題回報 |
| Dashboard SQL 跑得慢（1962 items × JOIN view） | 先實作再優化；超過 200ms 看 EXPLAIN，需要 index 再加 |
| CORS preflight 沒回正確 header | 檢查 `cors.Options.AllowedHeaders` 與 `AllowedMethods` 是否完整 |
| `go mod tidy` 之後 Docker build 失敗 | CLAUDE.md「Go 開發踩坑備忘」第 2 項：確認 go.sum 含所有 indirect deps |
| Context 用量超過 75% | Step 4/5 之間是天然 checkpoint，commit + 考慮 `/compact` |
| 工時超過 12h（1.5x 預估上限） | 暫停回報；考慮把 dashboard 拆到 M3b.5 |

---

## 8. 完成後請回報

PR description + 對話最終訊息包含：

1. PR URL
2. **PR description 全文**（CLAUDE.md SOP）
3. §5 acceptance criteria 結果（貼 curl 輸出與測試摘要）
4. 任何偏離 brief 的決策與理由
5. **建議回填 CLAUDE.md 的事項清單**
6. 建議的 M3c 優先級調整（若有）
