# M3a Hand-off Brief: DB Schema + Storage Layer + Translation Pipeline

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付一支 `feat/m3a-storage` PR，CI 全綠、§6 驗收條件全部 ✓ + 結果與 PR description 全文貼回對話。

---

## 0. 先讀這些再開始

你是新 session（前一個 M-stage 結束後 `/clear` 過），跨階段知識在檔案裡，不要靠對話記憶。動工前**至少**讀完：

1. `CLAUDE.md` — 執行環境、PR workflow、技術棧。**特別注意「Monorepo Docker / workspace-local module 模式」段落**，本 brief 新加 `packages` 依賴要照同 pattern
2. `docs/FF14_MarketWatch_Plan.md` §6（DB Schema）— 整體 schema 設計依據；本 brief 會基於它**並擴充 name_tc / name_en 兩個欄位**（plan 文件待 M3a PR 順手更新）
3. `docs/Journal.md` — M0/M1/M2 過程與決策
4. `docs/M1_Discovery.md`、`docs/M2_Discovery.md` — 過往 discovery 風格參考
5. `apps/urlshortener/` 全套 — **這是 reference implementation**，sqlc + goose + pgx + chi 的標準寫法都在這裡，特別讀：
   - `internal/db/` 看 sqlc 生成的檔案結構
   - `internal/db/migrations/001_create_urls.sql` 看 goose migration 寫法
   - `internal/db/query/urls.sql` 看 sqlc query 寫法
   - `cmd/api/main.go` 看 pgxpool + queries 初始化
   - `integration/api_test.go` 看 integration test 模式（用 `TEST_DATABASE_URL`）
6. `apps/ff14-marketwatch/internal/wiki/` 與 `apps/ff14-marketwatch/internal/universalis/` — M3a 要把這兩個輸出寫入 DB

---

## 1. 目標

讓 `ff14-marketwatch` 有完整 storage layer：

1. PostgreSQL schema：`items`、`market_snapshots`、`scrape_jobs` 三張表 + `latest_market` view
2. sqlc 產出強型別 query 函式
3. 啟動時自動跑 migration（goose 程式化呼叫，本機與 Docker 同 path）
4. Wiki scraper 結果 upsert 進 `items` 表
5. Universalis client 結果 upsert 進 `market_snapshots` 表
6. **Translation pipeline**：從 GitHub 拉 datamining CSV，填 `items.name_tc` / `items.name_en`
7. 一組 debug endpoints 證明整個 pipeline 跑得通（M3b 會被正式 admin endpoints 取代）
8. Integration tests 用 testcontainers-go 或既有 Postgres 驗證 repository 行為

**M3a 不做**：chi router、service 層、查詢 API、admin token 驗證 —— 那是 M3b。

---

## 2. 範圍

### 2.1 In scope

| 路徑 | 內容 |
|---|---|
| `apps/ff14-marketwatch/internal/db/migrations/` | 4 個 .sql 檔（items、market_snapshots、scrape_jobs、latest_market view） |
| `apps/ff14-marketwatch/internal/db/query/` | 3 個 .sql 檔（items、market_snapshots、scrape_jobs query） |
| `apps/ff14-marketwatch/internal/db/` | sqlc 自動產出（db.go、models.go、*.sql.go），**不手寫** |
| `apps/ff14-marketwatch/internal/translation/` | TranslationFetcher（GitHub CSV）+ parser + types |
| `apps/ff14-marketwatch/internal/storage/` | 薄薄的 helper（migration runner、upsert 包 sqlc）。**沒有真正的 repository pattern**——直接用 sqlc.Queries |
| `apps/ff14-marketwatch/internal/wiki/jobs.go` | 加 `JobNamesTC` map |
| `apps/ff14-marketwatch/cmd/api/main.go` | 初始化 pgx pool、執行 migration、新增 3 個 debug endpoints |
| `apps/ff14-marketwatch/internal/config/config.go` | 補 `TranslationCSVURL`、確保 `DATABASE_URL` required |
| `apps/ff14-marketwatch/integration/` | testcontainers-go integration tests（build tag: `integration`） |
| `apps/ff14-marketwatch/sqlc.yaml` | 已存在，確認 schema/queries path 對；可能要加 emit_json_tags 等選項 |
| `apps/ff14-marketwatch/.env.example` | 補 `TRANSLATION_TC_CSV_URL` 與 `TRANSLATION_EN_CSV_URL` |
| `apps/ff14-marketwatch/.github/...` 不存在；走 root `.github/workflows/ff14-ci.yml` | 啟用 M0 brief 寫的 commented-out postgres service block；加上 integration test step |
| `docker-compose.yml` | ff14 service env 補 `TRANSLATION_TC_CSV_URL` 與 `TRANSLATION_EN_CSV_URL` |
| `docs/FF14_MarketWatch_Plan.md` | §6 schema 加 name_tc / name_en，PR 首個 commit |
| `docs/M3a_Discovery.md` | 紀錄 CSV 結構抽樣與任何踩坑（鏡像 M1/M2） |

### 2.2 Out of scope（不要做）

- ❌ chi router（M3b）
- ❌ Service 層 / use case 抽象（M3b 直接用 sqlc.Queries 就好，先不過度設計）
- ❌ 任何 query API（`/items`、`/dashboard` 等是 M3b）
- ❌ Bearer auth middleware（M3b）
- ❌ 移除 M1 / M2 debug endpoints（M3b 才一起清）
- ❌ 動 urlshortener
- ❌ 動 `packages/httpclient`（必要時另開 PR）
- ❌ 任何 production-level deployment 處理（M6）

---

## 3. 設計細節

### 3.1 Migrations

放在 `apps/ff14-marketwatch/internal/db/migrations/`，goose 命名規則 `NNN_description.sql`，goose 標記 `-- +goose Up` / `-- +goose Down`。

#### `001_create_items.sql`

```sql
-- +goose Up
CREATE TABLE items (
    id         BIGINT PRIMARY KEY,
    name_cn    TEXT        NOT NULL,
    name_tc    TEXT,
    name_en    TEXT,
    level      INT         NOT NULL,
    job        TEXT        NOT NULL,
    category   TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_items_job_level ON items(job, level);

-- +goose Down
DROP TABLE IF EXISTS items;
```

#### `002_create_market_snapshots.sql`

```sql
-- +goose Up
CREATE TABLE market_snapshots (
    id                    BIGSERIAL    PRIMARY KEY,
    item_id               BIGINT       NOT NULL REFERENCES items(id),
    world_or_dc           TEXT         NOT NULL,
    min_price_nq          INT,
    min_price_hq          INT,
    current_avg_price     NUMERIC(12,2),
    regular_sale_velocity NUMERIC(10,4),
    nq_sale_velocity      NUMERIC(10,4),
    hq_sale_velocity      NUMERIC(10,4),
    units_for_sale        INT,
    units_sold            INT,
    last_upload_time      TIMESTAMPTZ,
    fetched_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_snap_item_world_fetched
    ON market_snapshots(item_id, world_or_dc, fetched_at DESC);

-- +goose Down
DROP TABLE IF EXISTS market_snapshots;
```

#### `003_create_scrape_jobs.sql`

```sql
-- +goose Up
CREATE TABLE scrape_jobs (
    id           BIGSERIAL    PRIMARY KEY,
    job_type     TEXT         NOT NULL,
    status       TEXT         NOT NULL,
    items_count  INT,
    error        TEXT,
    started_at   TIMESTAMPTZ  NOT NULL,
    finished_at  TIMESTAMPTZ
);

CREATE INDEX idx_scrape_jobs_started ON scrape_jobs(started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS scrape_jobs;
```

#### `004_create_latest_market_view.sql`

```sql
-- +goose Up
CREATE VIEW latest_market AS
SELECT DISTINCT ON (item_id, world_or_dc) *
FROM market_snapshots
ORDER BY item_id, world_or_dc, fetched_at DESC;

-- +goose Down
DROP VIEW IF EXISTS latest_market;
```

### 3.2 sqlc query 檔（`internal/db/query/`）

#### `items.sql`

```sql
-- name: UpsertItem :exec
INSERT INTO items (id, name_cn, level, job, category)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO UPDATE SET
    name_cn    = EXCLUDED.name_cn,
    level      = EXCLUDED.level,
    job        = EXCLUDED.job,
    category   = EXCLUDED.category,
    updated_at = NOW();

-- name: UpdateItemTranslation :exec
UPDATE items
SET name_tc = $2, name_en = $3, updated_at = NOW()
WHERE id = $1;

-- name: GetItem :one
SELECT * FROM items WHERE id = $1;

-- name: ListItemsByJob :many
SELECT * FROM items WHERE job = $1 ORDER BY level, id;

-- name: ListAllItems :many
SELECT * FROM items ORDER BY job, level, id;

-- name: CountItems :one
SELECT COUNT(*) FROM items;

-- name: CountItemsMissingTC :one
SELECT COUNT(*) FROM items WHERE name_tc IS NULL;
```

#### `market_snapshots.sql`

```sql
-- name: InsertMarketSnapshot :exec
INSERT INTO market_snapshots (
    item_id, world_or_dc,
    min_price_nq, min_price_hq, current_avg_price,
    regular_sale_velocity, nq_sale_velocity, hq_sale_velocity,
    units_for_sale, units_sold, last_upload_time
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
);

-- name: GetLatestMarketForItem :one
SELECT * FROM latest_market WHERE item_id = $1 AND world_or_dc = $2;

-- name: ListLatestMarketByWorld :many
SELECT * FROM latest_market WHERE world_or_dc = $1 ORDER BY item_id;
```

#### `scrape_jobs.sql`

```sql
-- name: CreateScrapeJob :one
INSERT INTO scrape_jobs (job_type, status, started_at)
VALUES ($1, 'running', NOW())
RETURNING id;

-- name: FinishScrapeJob :exec
UPDATE scrape_jobs
SET status = $2, items_count = $3, error = $4, finished_at = NOW()
WHERE id = $1;

-- name: ListRecentScrapeJobs :many
SELECT * FROM scrape_jobs ORDER BY started_at DESC LIMIT $1;
```

### 3.3 sqlc.yaml 確認

M0 已建。確認內容大致：
```yaml
version: "2"
sql:
  - engine: "postgresql"
    queries: "internal/db/query/"
    schema: "internal/db/migrations/"
    gen:
      go:
        package: "db"
        out: "internal/db"
        emit_json_tags: true
        emit_prepared_queries: false
        emit_interface: false
```

跑 `sqlc generate` 應產出 `internal/db/{db,models,items.sql,market_snapshots.sql,scrape_jobs.sql}.go`。**這些檔案要 commit**，但**不要手動編輯**。

### 3.4 Migration runner（在 Go code 裡跑 goose）

不用 entrypoint.sh / CLI dance；main.go 啟動時直接跑：

```go
import (
    "database/sql"
    "github.com/pressly/goose/v3"
)

//go:embed internal/db/migrations/*.sql
var migrationsFS embed.FS

func runMigrations(db *sql.DB) error {
    goose.SetBaseFS(migrationsFS)
    if err := goose.SetDialect("postgres"); err != nil {
        return err
    }
    return goose.Up(db, "internal/db/migrations")
}
```

這樣本機 dev 與 Docker 都走同樣 path。原本 `entrypoint.sh` 裡的 goose CLI 步驟**可以保留**作為 fallback，但 main.go 跑過後 goose 會記 `goose_db_version`，重複跑無害。或者直接從 entrypoint 拿掉 goose call、只跑 `./server`。任選；推薦後者（單一 source of truth）。

### 3.5 Translation Fetcher（`internal/translation/`）

**兩個來源、兩個 parser、共用 fetcher 與 sync。**

```
translation/
├── fetcher.go        # 從任意 GitHub raw URL 拉 CSV（reuse packages/httpclient）
├── parser.go         # 定義 Parser interface，輸出 map[int]string（ID → 名字）
├── parser_tc.go      # 解 thewakingsands/ffxiv-datamining-tc 的 Item.csv（繁中）
├── parser_en.go      # 解 xivapi/ffxiv-datamining 的 csv/en/Item.csv（英文）
├── sync.go           # 高階：FetchAndSync 並行拉兩個 CSV → parse → 批次 UPDATE
├── types.go
├── parser_tc_test.go # fixture-driven
├── parser_en_test.go # fixture-driven
├── fetcher_test.go   # httptest mock
├── sync_test.go      # integration-style，驗 update 確實寫入 DB
└── testdata/
    ├── sample_tc.csv   # 手寫的 TC 格式 sample（含 header 3 行 + 空 row + 真實 row）
    └── sample_en.csv   # 手寫的 EN 格式 sample（header 1 行 + 真實 row）
```

#### 兩個 CSV 來源的格式差異（**很重要，別搞混**）

| 維度 | TC（thewakingsands） | EN（xivapi） |
|---|---|---|
| URL | `raw.githubusercontent.com/thewakingsands/ffxiv-datamining-tc/<hash>/Item.csv` | `raw.githubusercontent.com/xivapi/ffxiv-datamining/<hash>/csv/en/Item.csv` |
| Header 行數 | **3 行**（位置編號 / 欄位名 / 型別） | **1 行**（直接是欄位名） |
| 第一資料行 | row 4 | row 2 |
| ID 欄位 | row 1 的 `key`（陣列 index 0） | row 1 的 `#`（陣列 index 0） |
| 顯示名稱欄位 | row 2 的 `Name`（陣列 index 10） | row 1 的 `Name`（陣列 index 4） |
| 空 row 判斷 | `Singular == ""` | `Name == ""` |

⚠️ **不要硬寫 index 4 / 10**。每個 parser 先 parse header 找到 "Name" 欄位 index，再用該 index 取值。這樣即使 datamining repo 之後改欄位順序也不會壞。

#### Parser interface

```go
// Parser 將 CSV 內容解析為 map[itemID] => 顯示名稱（TC 或 EN，看實作）。
type Parser interface {
    Parse(r io.Reader) (map[int]string, error)
}
```

#### TC parser（`parser_tc.go`）

```go
type TCParser struct{}

func (TCParser) Parse(r io.Reader) (map[int]string, error) {
    // 1. encoding/csv.NewReader, LazyQuotes=true
    // 2. 跳過 row 1（位置編號）
    // 3. row 2 是欄位名 — 找到 "Name" 的 index（預期 10）
    // 4. 跳過 row 3（型別）
    // 5. row 4+ 是資料：col 0 是 ID，col[NameIdx] 是繁中名
    // 6. 過濾 Singular == "" 的空 row
    // 7. 回傳 map[int]string
}
```

#### EN parser（`parser_en.go`）

```go
type ENParser struct{}

func (ENParser) Parse(r io.Reader) (map[int]string, error) {
    // 1. encoding/csv.NewReader
    // 2. row 1 是欄位名 — 找到 "Name" 的 index（預期 4）
    // 3. row 2+ 是資料：col 0 是 ID，col[NameIdx] 是英文名
    // 4. 過濾 Name == "" 的空 row
    // 5. 回傳 map[int]string
}
```

#### Sync 邏輯（`sync.go`）

```go
// FetchAndSync 並行抓 TC 與 EN 兩個 CSV，merge by item_id，
// 對 DB 既有 items 批次執行 UPDATE items SET name_tc=$2, name_en=$3 WHERE id=$1。
//
// 回傳：
//   updated     — 成功 update 的 item 數
//   missingTC   — DB 有但 TC CSV 找不到的 ID 數
//   missingEN   — DB 有但 EN CSV 找不到的 ID 數
//   err         — 任一 fetch 或 parse 失敗就回 error；DB update 中途失敗也回
func FetchAndSync(ctx context.Context, q *db.Queries, fetcher *Fetcher, tcURL, enURL string) (updated, missingTC, missingEN int, err error)
```

實作要點：
- 用 `golang.org/x/sync/errgroup`（如果沒在 go.mod 就加）並行拉兩個 CSV，省一半時間
- 已知 items（從 `q.ListAllItems` 拿 ID 集合）跟 parser 結果做 join
- Update 邏輯：1962 個 UPDATE 用簡單 for loop 就好，**先求對、不求快**。`pgx.CopyFrom` 暫存 table 是 v1.x 優化空間
- 兩個 CSV 都 ≥ 100MB 等級時要 streaming 解析；但 TC ~3MB、EN ~30MB（v7.x），全載入記憶體沒問題

#### URL pinning

TC URL 已經由使用者 pin 在 commit `6d2c64b5c9de7369b0b9d4e3fa0fe318d7c374af`，**不要動**。

EN URL 使用者給的是 master branch，**需要 pin 一個 commit hash**避免日後 repo 改動造成 reproducibility 問題。Step 0 discovery 時用 `gh api repos/xivapi/ffxiv-datamining/commits/master --jq .sha` 抓現在的 HEAD，寫進 `TRANSLATION_EN_CSV_URL` default 與 `.env.example`。在 `docs/M3a_Discovery.md` 紀錄為什麼選那個 commit（一般就是「當下 HEAD」）。

### 3.6 `jobs.go` 加 JobLocales 結構

把 8 個製作職業的多語顯示名稱集中在一個 struct map，方便之後 dashboard / UI 直接查。
**繁中服遊戲內實際用詞由使用者確認過**（不是猜測）。

```go
// JobLocales 是單一職業在各語系的顯示名稱集合。
// CN 是簡中（wiki 解析用），TC 是繁中服遊戲內，EN 是英文。
// 三字母縮寫就是 map 的 key（如 "CRP"），所以結構內不重複放。
type JobLocales struct {
    NameCN string // 簡中：灰機 wiki 顯示與 parser 用
    NameTC string // 繁中：繁中服遊戲內顯示
    NameEN string // 英文：FFXIV 官方英文名（與 Universalis、XIVAPI 對齊）
}

// JobLocalesByCode：8 個製作職業的完整對照表。
// 不從 ClassJob.csv 動態載入，因為 8 個固定值不值得整套 CSV pipeline。
// 繁中名稱已由繁中服玩家確認；不要憑簡轉繁修改。
var JobLocalesByCode = map[string]JobLocales{
    JobCRP: {NameCN: "刻木匠", NameTC: "木工師",   NameEN: "Carpenter"},
    JobBSM: {NameCN: "锻铁匠", NameTC: "鍛造師",   NameEN: "Blacksmith"},
    JobARM: {NameCN: "铸甲匠", NameTC: "甲冑師",   NameEN: "Armorer"},
    JobGSM: {NameCN: "雕金匠", NameTC: "金工師",   NameEN: "Goldsmith"},
    JobLTW: {NameCN: "制革匠", NameTC: "皮革師",   NameEN: "Leatherworker"},
    JobWVR: {NameCN: "裁衣匠", NameTC: "裁縫師",   NameEN: "Weaver"},
    JobALC: {NameCN: "炼金术士", NameTC: "鍊金術師", NameEN: "Alchemist"},
    JobCUL: {NameCN: "烹调师", NameTC: "烹調師",   NameEN: "Culinarian"},
}
```

注意 `NameCN` 跟 M2 既有的 `JobsByChineseName` map 是同一份資料（一個是 code→name，一個是 name→code）。**不要刪掉 `JobsByChineseName`**，parser 仍會用它做 wiki 簡中名 → code 的查找。`JobLocalesByCode` 是給未來 dashboard / UI 用的。

順手新增一個 helper：

```go
// JobNameTC 是常用的繁中名取值快捷函式；找不到就回傳 code 本身當 fallback。
func JobNameTC(code string) string {
    if jl, ok := JobLocalesByCode[code]; ok && jl.NameTC != "" {
        return jl.NameTC
    }
    return code
}
```

可加對應的 `JobNameCN` / `JobNameEN` 但 v1 用不到的話可不寫，等真的需要再補。

### 3.7 Config 補欄位

```go
type Config struct {
    // ... 既有欄位 ...
    DatabaseURL          string  `envconfig:"DATABASE_URL" required:"true"`  // 改成 required
    TranslationTCCSVURL  string  `envconfig:"TRANSLATION_TC_CSV_URL" default:"https://raw.githubusercontent.com/thewakingsands/ffxiv-datamining-tc/6d2c64b5c9de7369b0b9d4e3fa0fe318d7c374af/Item.csv"`
    TranslationENCSVURL  string  `envconfig:"TRANSLATION_EN_CSV_URL" default:"https://raw.githubusercontent.com/xivapi/ffxiv-datamining/<HEAD_HASH_FROM_STEP_0>/csv/en/Item.csv"`
}
```

⚠️ `<HEAD_HASH_FROM_STEP_0>` 是 placeholder。Step 0 discovery 抓到 xivapi/ffxiv-datamining 當下的 HEAD commit hash 後替換進去；Code 與 `.env.example` 都改。

`.env.example` 補：
```
# TC source (繁中)：thewakingsands/ffxiv-datamining-tc — pinned to specific commit
TRANSLATION_TC_CSV_URL=https://raw.githubusercontent.com/thewakingsands/ffxiv-datamining-tc/6d2c64b5c9de7369b0b9d4e3fa0fe318d7c374af/Item.csv

# EN source (英文)：xivapi/ffxiv-datamining — pinned to specific commit
# Updating either URL requires running POST /api/v1/debug/db/refresh-items afterwards.
TRANSLATION_EN_CSV_URL=https://raw.githubusercontent.com/xivapi/ffxiv-datamining/<HEAD_HASH_FROM_STEP_0>/csv/en/Item.csv
```

docker-compose.yml 的 ff14 service env 也要補這兩個變數。

### 3.8 main.go 新增

啟動順序：
1. Load config（DATABASE_URL 現在 required）
2. Build pgx pool
3. Run migrations（embedded goose）
4. Build queries（`db.New(stdlib.OpenDBFromPool(pool))`，跟 urlshortener 一樣）
5. Build httpclient instances（universalis、wiki 已有，新增 translation —— 可以 reuse wiki 的 client 或新建一個，建議**新建**避免 rate limit 互相干擾）
6. Build domain clients（universalis、wiki、translation）
7. Register debug endpoints（M1/M2 既有的保留 + 新增 3 個）

新增 3 個 debug endpoint：

| Method & Path | 行為 |
|---|---|
| `GET /api/v1/debug/db/health` | pgx ping，回 `{"db":"ok"}` |
| `POST /api/v1/debug/db/refresh-items` | 跑 wiki → upsert items → fetch CSV → update translations。寫一筆 scrape_jobs。回 summary JSON |
| `POST /api/v1/debug/db/refresh-prices?ids=5057,5058` | 跑 universalis FetchMulti（**限指定 ID 避免轟炸 API**）→ upsert market_snapshots。寫一筆 scrape_jobs。回 summary JSON |
| `GET /api/v1/debug/db/items?limit=20` | SELECT items LIMIT，回傳列表 |
| `GET /api/v1/debug/db/jobs` | SELECT recent scrape_jobs，回傳列表 |

5 個 endpoints 都是 debug 性質、M3b 會清掉。用 `http.NewServeMux` 即可，**不要為了這個導入 chi**。

### 3.9 Integration tests

放 `apps/ff14-marketwatch/integration/`，build tag `integration`（與 urlshortener 同 pattern）。

兩條路擇一：

**路徑 A：用既有的 `TEST_DATABASE_URL` 模式（推薦）**

跟 urlshortener 一致。CI workflow 起 postgres service container，本機跑 `make dev-up` 後設環境變數指向那個 DB。

**路徑 B：testcontainers-go**

每個 test 各自起 postgres container。完全隔離，但慢 + 加新依賴。

**選 A**。urlshortener 已經有 working pattern，模仿即可，零學習成本。

需要的 integration tests：
1. `TestUpsertItem_NewAndUpdate` — 新增 + 同 ID 再 upsert 確認欄位更新
2. `TestUpdateItemTranslation_NullableNameTC` — 確認 name_tc 可空可更新
3. `TestInsertMarketSnapshot_AndLatestView` — 寫兩筆同 item 的 snapshot，view 回最新那筆
4. `TestScrapeJob_Lifecycle` — Create → Finish 兩步、狀態正確
5. `TestRefreshItemsEndToEnd` — wiki client（mock）+ translation fetcher（mock）+ DB 全串起來

每個 test 自己 `BEGIN; ... ROLLBACK;` 或前置 `TRUNCATE`，避免互相污染。urlshortener 看它怎麼做就照做。

CI workflow 啟用：把 `ff14-ci.yml` 裡 M0 brief 留的 commented `# services:\n#   postgres:` 區塊取消註解、加 `goose` install + `go test -tags integration` step。**對齊 `urlshortener-ci.yml`**。

---

## 4. 執行步驟

### Step 1 — branch + 先修 plan 文件

```bash
git checkout main && git pull
git checkout -b feat/m3a-storage

# Plan 文件加 name_tc / name_en 欄位、註明 datamining 來源
git add docs/FF14_MarketWatch_Plan.md
git commit -m "docs(plan): add name_tc and name_en columns to items schema"
```

`FF14_MarketWatch_Plan.md` §6 的 items 表 SQL 加：
```sql
    name_tc      TEXT,                                  -- 繁中服遊戲內顯示名（來自 datamining CSV）
    name_en      TEXT,                                  -- 英文名（v1 暫不填）
```
並把 §6 上方註解改成 `name_cn`（從 `name_zh` 改）：
```sql
    name_cn      TEXT NOT NULL,                         -- 簡中名（來自灰機 wiki）
```

### Step 2 — Migrations + 第一次跑通 DB 連線

寫 4 個 migration。在 main.go 加 embedded migrations runner + 把 DATABASE_URL 改 required。`make dev-up` 起 postgres，看 `docker exec monorepo-postgres psql -U postgres ff14_marketwatch -c "\dt"` 確認 4 個表 + view 都建好。

commit：`feat(db): add migrations for items, market_snapshots, scrape_jobs, latest_market view`

### Step 3 — sqlc query + 生成

寫 3 個 query 檔，跑 `sqlc generate`（先在本機 `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`）。檢查 `internal/db/` 生成檔案。

commit：`feat(db): add sqlc queries and generated code for items/market/jobs`

⚠️ Context checkpoint：到這裡是 M3a 一半，建議考慮 `/compact` 後再進 Step 4。

### Step 4 — Translation pipeline（**兩個 parser**）

依序：

1. 寫 `parser.go`（Parser interface）+ `types.go`
2. 寫 `parser_tc.go` + `parser_tc_test.go` 用 `testdata/sample_tc.csv` 跑 RED→GREEN
3. 寫 `parser_en.go` + `parser_en_test.go` 用 `testdata/sample_en.csv` 跑 RED→GREEN
4. 寫 `fetcher.go` + `fetcher_test.go`（用 httptest mock GitHub raw；TC URL 跟 EN URL 共用同一個 fetcher 函式）
5. 寫 `sync.go` + `sync_test.go`（用 `errgroup` 並行抓兩個 CSV，merge 後批次 UPDATE；test 走真實 DB 驗證 `name_tc` 與 `name_en` 都進去了）

commit（分多個小步驟比較好讀，例子）：
```
feat(translation): add Parser interface and TC parser
feat(translation): add EN parser  
feat(translation): add fetcher with httpclient
feat(translation): add concurrent FetchAndSync with errgroup
```

### Step 5 — `jobs.go` 加 JobLocales

純文字編輯。

commit：`feat(wiki): add JobNamesTC map for traditional Chinese display`

### Step 6 — main.go wire up + debug endpoints

- pgx pool 建立
- migration runner 呼叫
- queries 初始化
- translation httpclient + fetcher 建立
- 5 個 debug endpoints register
- handler 邏輯內小心：refresh-items 可能跑 30 秒（wiki 8 子頁 + CSV fetch + 1962 個 update）—— 用 `context.WithTimeout(r.Context(), 2*time.Minute)`

commit：`feat(api): wire DB pool and debug endpoints for M3a verification`

### Step 7 — Integration tests + CI

- 寫 5 個 integration test（§3.9 列表）
- 啟用 `.github/workflows/ff14-ci.yml` 的 postgres service 與 integration test step
- 本機 `cd apps/ff14-marketwatch && go test -tags integration ./integration/...` 跑過

commit：`test(ff14): add integration tests for storage layer; enable postgres in CI`

### Step 8 — 本機 end-to-end 驗證

```bash
make dev-up
sleep 10

# 1. DB 起來
curl http://localhost:8081/api/v1/debug/db/health
# 預期: {"db":"ok"}

# 2. 拉 wiki + translations 入庫
curl -X POST http://localhost:8081/api/v1/debug/db/refresh-items
# 預期: 30-60 秒回 {"items_upserted":1962, "translations_filled": N, "missing_tc": M, "duration_seconds": ...}

# 3. 確認 items 有東西、name_tc 大部分有
curl "http://localhost:8081/api/v1/debug/db/items?limit=5" | jq
# 預期: 5 筆 items，name_cn 全有、name_tc 多數有（少數新物品可能 null）

# 4. 拉一筆價格
curl -X POST "http://localhost:8081/api/v1/debug/db/refresh-prices?ids=5057"
# 預期: {"snapshots_inserted":1, ...}

# 5. 看 scrape_jobs
curl http://localhost:8081/api/v1/debug/db/jobs | jq
# 預期: 至少 2 筆（refresh-items 與 refresh-prices）

make dev-down
```

### Step 9 — push + PR

```bash
git push -u origin HEAD
gh pr create --fill --base main \
  --title "feat: M3a DB schema, sqlc, translation pipeline, debug endpoints"
```

**PR description 必須包含：**
- §6 acceptance criteria 全部勾選 + 每項證據（指令輸出）
- 偏離 brief 的決策
- 建議回填 CLAUDE.md 的事項
- M3a 過程中的踩坑與 follow-up

**PR description 寫完後請整段貼回對話**（CLAUDE.md 的 PR 規則 SOP）。

不要自己 merge。

---

## 5. Acceptance Criteria

### 5.1 Schema & DB

- [ ] `make dev-up` 起來後，`docker exec monorepo-postgres psql -U postgres ff14_marketwatch -c "\dt+ \dv+"` 顯示 3 table + 1 view
- [ ] migration runner 在 main.go 啟動時跑、`goose_db_version` 表存在且記到 4
- [ ] `DATABASE_URL` 未設定時 main.go 啟動失敗（required）

### 5.2 sqlc

- [ ] `internal/db/` 包含生成的 `db.go`、`models.go`、`items.sql.go`、`market_snapshots.sql.go`、`scrape_jobs.sql.go`
- [ ] `sqlc generate` 重跑 idempotent（無 diff）
- [ ] sqlc 生成檔已 commit

### 5.3 Translation pipeline

- [ ] `internal/translation/` 包含 fetcher、parser interface、parser_tc、parser_en、sync、types
- [ ] **TC parser** unit test 用 `testdata/sample_tc.csv`（3 行 header + 空 row + 真實 row）
- [ ] **EN parser** unit test 用 `testdata/sample_en.csv`（1 行 header + 真實 row）
- [ ] fetcher unit test 用 httptest mock GitHub raw
- [ ] sync test 確認 TC 與 EN 結果都進 DB（name_tc 與 name_en 兩欄位都被 update）
- [ ] coverage `internal/translation` ≥ 75%
- [ ] `TRANSLATION_TC_CSV_URL` 與 `TRANSLATION_EN_CSV_URL` 都 pin 到具體 commit hash（不是 master）

### 5.4 Integration tests

- [ ] `cd apps/ff14-marketwatch && go test -tags integration ./integration/...` 本機綠
- [ ] 至少 5 個 integration test（對應 §3.9 列表）
- [ ] CI `ff14-marketwatch CI` 加上 postgres service + integration test step、CI 綠

### 5.5 End-to-end debug

- [ ] `GET /api/v1/debug/db/health` 回 `{"db":"ok"}`
- [ ] `POST /api/v1/debug/db/refresh-items` 成功；DB 內 `SELECT COUNT(*) FROM items` >= 1900
- [ ] `SELECT COUNT(*) FROM items WHERE name_tc IS NOT NULL` 占總數 >= 80%
- [ ] `SELECT COUNT(*) FROM items WHERE name_en IS NOT NULL` 占總數 >= 80%
- [ ] 至少抽查 3 個任意 itemID，確認三語欄位都不為空、且語意一致（例：itemID 4 應該是 `name_cn=风之碎晶` / `name_tc=風之碎晶` / `name_en=Wind Shard`，同樣物品的三種翻譯）
- [ ] `POST /api/v1/debug/db/refresh-prices?ids=5057` 成功；`SELECT * FROM market_snapshots WHERE item_id=5057` 有 1 筆
- [ ] `GET /api/v1/debug/db/jobs` 回至少 2 筆

### 5.6 文件與 PR

- [ ] Plan §6 schema 已加 name_tc / name_en（PR 首個 commit）
- [ ] `docs/M3a_Discovery.md` 存在（可短，至少記錄 CSV 抽樣與你決定的 NameEN 處理方式）
- [ ] CLAUDE.md 建議回填項列在 PR description
- [ ] PR description 全文已貼回對話

---

## 6. 不要做（重申）

- ❌ chi router、service 層、admin auth（M3b）
- ❌ 移除 M1/M2 debug endpoints（M3b）
- ❌ 動 urlshortener
- ❌ 動 packages/httpclient
- ❌ ClassJob.csv（jobs.go hardcoded 就好）
- ❌ 直接 push main / 自己 merge PR

---

## 7. 風險與升級時機

| 訊號 | 處理 |
|---|---|
| sqlc 在 Windows 裝不起來 | 紀錄錯誤，回報。可考慮 docker 跑 sqlc（`docker run --rm sqlc/sqlc generate`） |
| GitHub raw fetch CSV 失敗（rate limit / 網路） | retry；持續失敗則記錄、回報 |
| migration 跑不通（schema 錯字、syntax error） | 修，每次都 down + up reset 本機 DB 驗證可重跑 |
| testcontainers 路線出問題 | 切回路徑 A（既有 postgres + TEST_DATABASE_URL） |
| Context 用量超過 75% | Step 3、Step 6 之間都是天然 checkpoint，commit + 考慮 `/compact` |
| 工時超過 12h（1.5x 預估上限） | 暫停回報；可能要把 translation pipeline 拉成 M3a.5 |
| 繁中服玩家後續說 JobNamesTC 不對 | 不擋本 PR；改名是 1 行 commit |

---

## 8. 完成後請回報

PR description + 對話最終訊息包含：

1. PR URL
2. **PR description 全文**（CLAUDE.md SOP 要求）
3. §5 全部 checklist 結果（貼指令輸出）
4. 任何偏離 brief 的決策與理由
5. **建議回填 CLAUDE.md 的事項清單**
6. 建議的 M3b 優先級調整（若有）
