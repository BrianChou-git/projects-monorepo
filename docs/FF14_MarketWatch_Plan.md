# FF14 籌備軍需品市場價格追蹤 — Monorepo 實作計劃

> 將既有的 **urlshortener** 與新專案 **ff14-marketwatch** 整合為 Go monorepo，提供 Web UI 讓使用者快速查看大國防聯軍籌備物品的當前最低價與日均銷量。

---

## 1. 專案目標與使用情境

身為 FF14 玩家，每天上午 4 點軍需品池會更新，玩家想知道：

- 今天哪些籌備物品在自己的伺服器上「賣得快又賣得貴」（高市場營業額（revenue））

> **v1 計算的是售價×銷量的單日營業額，未含製作成本；v1.x 預計加入 Recipe + 素材成本以計算真實 ROI。**
- 親手做來繳交划算，還是直接到市場板買來繳划算
- v1 不追蹤每日星號物品；v1.x 預計另加 `daily_supply_quest` 表

這個工具一次抓灰機 wiki 的籌備物品總表，再批次查 Universalis 拿到每件物品在**繁中服各 World** 的當前最低價與日均銷量。

### 範圍限定（v1）

- **只支援繁中服（Region = 繁中服 / DC = 陸行鳥）下的 worlds**，使用者不需要選 DC 或 World；
  前端要嘛預設挑一個 world、要嘛聚合繁中服 DC 結果。
- **籌備物品總表為「半靜態資料」**：第一次手動匯入後存進 DB，後續只在管理端 API 被呼叫時才重新匯入，不做每日排程。
- 價格資料才是即時/排程更新的對象。

---

## 2. 整體架構總覽

```
┌────────────────────────────────────────────────────────────────┐
│                     ff14-marketwatch (Web UI)                  │
│   Next.js / SvelteKit  ←─OpenAPI contract─→  Go HTTP API       │
└────────────────────────────────────────────────────────────────┘
                                ↑
                                │ SQL
                                ↓
┌────────────────────────────────────────────────────────────────┐
│                          PostgreSQL                             │
│   items │ market_snapshots │ scrape_jobs │ urlshortener tables │
└────────────────────────────────────────────────────────────────┘
                                ↑
              ┌─────────────────┴─────────────────┐
              │                                   │
   ┌──────────┴───────────┐         ┌─────────────┴────────────┐
   │  Wiki Scraper        │         │  Universalis Updater Job │
   │  (admin API 觸發)     │         │  (cron 每 30~60 分鐘)    │
   │  MediaWiki API       │         │  /api/v2/{world}/{ids}   │
   └──────────────────────┘         └──────────────────────────┘
              ↓                                   ↓
   https://ff14.huijiwiki.com         https://universalis.app
                                      （僅查詢繁中服 worlds）
```

一個 wiki 爬蟲（手動觸發）+ 一個價格 cron + 一個 HTTP API + 一個 Web 前端，共用 PostgreSQL。urlshortener 維持原樣，只是與新專案共用基礎建設（DB、共用 packages、CI/CD）。

---

## 3. Monorepo 目錄結構（Go Workspaces）

選用 **Go 1.18+ 原生 `go.work`**，而不是 single-module monorepo 或 Bazel。理由：

- 每個 app 仍是獨立 `go.mod`，邊界清楚、可獨立 release
- 開發時 `go work use ./apps/xxx` 一行就能跨模組跳轉
- 與 GitHub Actions matrix build 天然契合
- 學習成本低，符合 side project 規模

```
projects-monorepo/
├── go.work                          # 宣告所有 modules
├── go.work.sum
├── README.md
├── Makefile                         # 共用指令：lint / test / build / migrate
├── docker-compose.yml               # postgres + redis + 兩個 apps
├── .github/
│   └── workflows/
│       ├── ci.yml                   # matrix: [urlshortener, ff14-marketwatch]
│       └── deploy-ff14.yml
│
├── apps/
│   ├── urlshortener/                # 既有專案搬進來
│   │   ├── go.mod
│   │   ├── cmd/server/main.go
│   │   └── internal/...
│   │
│   └── ff14-marketwatch/
│       ├── go.mod
│       ├── cmd/
│       │   ├── api/main.go          # HTTP API server
│       │   ├── scraper/main.go      # 一次性 wiki 爬蟲（也可被 scheduler 呼叫）
│       │   └── scheduler/main.go    # 內建排程 worker（價格更新）
│       ├── internal/
│       │   ├── domain/              # Item, MarketSnapshot 等 entity
│       │   ├── repository/          # postgres 實作（sqlc 產出 or pgx 手寫）
│       │   ├── service/             # 業務邏輯：合併 item + price，計算 revenue（v1 非真實 ROI，見 §13.6）
│       │   ├── handler/             # HTTP handlers (chi router)
│       │   ├── universalis/         # Universalis API client
│       │   ├── wiki/                # MediaWiki scraper
│       │   └── scheduler/           # cron 註冊與 job runner
│       ├── migrations/              # golang-migrate SQL 檔
│       ├── openapi.yaml             # API 規格（可加分）
│       └── web/                     # 前端（若選 SSR 內嵌方案）
│
├── packages/                        # 共用 Go modules
│   ├── httpclient/                  # retry + rate-limit 的 http.Client wrapper
│   │   └── go.mod
│   ├── logger/                      # slog 封裝
│   │   └── go.mod
│   ├── config/                      # envconfig / viper 包裝
│   │   └── go.mod
│   └── database/                    # pgx pool + migration runner
│       └── go.mod
│
└── deployments/
    ├── docker/
    │   ├── ff14-api.Dockerfile
    │   ├── ff14-scheduler.Dockerfile
    │   └── urlshortener.Dockerfile
    └── fly/                          # fly.toml × 2
```

### `go.work` 範例

```go
go 1.22

use (
    ./apps/urlshortener
    ./apps/ff14-marketwatch
    ./packages/httpclient
    ./packages/logger
    ./packages/config
    ./packages/database
)
```

### 共用 packages 的引入方式

各 app 在自己的 `go.mod` 加：

```go
require github.com/brian76420/projects-monorepo/packages/httpclient v0.0.0
require github.com/brian76420/projects-monorepo/packages/logger v0.0.0
```

開發階段 `go.work` 會自動替換為本地路徑；release 時打 git tag（如 `packages/httpclient/v0.1.0`）即可像獨立 module 發版。

---

## 4. Universalis API 整合設計

### 4.1 已驗證的關鍵端點

| 用途 | Method & Path | 備註 |
|---|---|---|
| 取得指定伺服器/DC 的單一或多個物品當前市場資料 | `GET /api/v2/{worldDcRegion}/{itemId1,itemId2,...}` | **一次最多 100 個 itemID**；本專案 `worldDcRegion` 固定為繁中服 DC「陸行鳥」或其下 worlds |
| 僅取交易歷史 | `GET /api/v2/history/{worldDcRegion}/{itemIds}` | 較輕量 |
| 取所有可在市場板交易的 itemID 清單 | `GET /api/v2/marketable` | 用來篩掉不可交易物品 |
| 取所有 DC 與所屬 World | `GET /api/v2/data-centers` | **僅初始化時呼叫一次**，把繁中服的 world 清單寫入設定檔；不對外開放選單 |
| Aggregated 端點 | `GET /api/v2/aggregated/{worldDcRegion}/{itemIds}` | 較新的批次彙整資料 |

### 4.1.1 範圍限定的實作意涵

由於 v1 只跑繁中服：

- World 清單寫死在設定檔（例如 `config/worlds.yaml`），不需要 `/api/v1/worlds` 端點
- 排程時直接迭代設定檔中的 world 列表（陸行鳥 DC 目前有 5~6 個 world），呼叫 `GET /api/v2/{world}/{ids}`
- 也可以**只查 DC 層級**（`GET /api/v2/陸行鳥/{ids}`）拿整個 DC 的彙整最低價，這樣 API 呼叫次數從 N×worlds 降到 N，速度與成本都好很多
- v2 若要擴張到其他 region，只要改設定檔即可，**不會動到 schema 與業務邏輯**

### 4.2 實測回應重點欄位（我已實際打過 `/api/v2/Aegis/5057`）

```jsonc
{
  "itemID": 5057,
  "worldID": 90,
  "worldName": "Aegis",
  "lastUploadTime": 1779913931689,        // 最後一次有玩家上傳資料的時間
  "listings": [ /* 當前掛單列表 */ ],
  "recentHistory": [ /* 最近交易 */ ],

  // ★ 這就是你要的「目前最低價」
  "minPrice": 70,
  "minPriceNQ": 80,
  "minPriceHQ": 70,

  // ★ 這就是你要的「日均銷量」(每日銷售件數，加權)
  "regularSaleVelocity": 15.285714,
  "nqSaleVelocity": 14.571428,
  "hqSaleVelocity": 0.71428573,

  // 其他可順手存的指標
  "currentAveragePrice": 165.75,
  "currentAveragePriceNQ": 149.875,
  "currentAveragePriceHQ": 197.5,
  "unitsForSale": 294,
  "unitsSold": 107
}
```

`regularSaleVelocity` 就是 Universalis 計算過的「每天賣掉幾件」指標，**直接用這個欄位即可**，不需要自己從 history 重算。

### 4.3 速率限制與禮儀

Universalis 本身沒有硬性 rate limit 文件，但社群與專案 README 建議：

- 全域不要超過 **~25 req/s**
- 善用 multi-item 端點（100 個 ID 一次拿）
- **必須**加上識別性 `User-Agent`，例如：
  `ff14-marketwatch/0.1 (+https://github.com/brian76420/projects-monorepo)`
- 失敗時尊重 5xx，做指數退避

### 4.4 Go client 草案

```go
// apps/ff14-marketwatch/internal/universalis/client.go
package universalis

import (
    "context"
    "fmt"
    "net/http"
    "strings"
    "time"

    "golang.org/x/time/rate"
)

type Client struct {
    http    *http.Client
    limiter *rate.Limiter
    base    string
    ua      string
}

func New() *Client {
    return &Client{
        http:    &http.Client{Timeout: 15 * time.Second},
        limiter: rate.NewLimiter(rate.Limit(20), 5), // 20 req/s, burst 5
        base:    "https://universalis.app",
        ua:      "ff14-marketwatch/0.1 (+https://github.com/brian76420/...)",
    }
}

// FetchCurrent 一次取最多 100 個物品的當前市場資料
func (c *Client) FetchCurrent(ctx context.Context, world string, itemIDs []int) (*CurrentResponse, error) {
    if err := c.limiter.Wait(ctx); err != nil {
        return nil, err
    }
    ids := joinInts(itemIDs)
    url := fmt.Sprintf("%s/api/v2/%s/%s", c.base, world, ids)
    req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
    req.Header.Set("User-Agent", c.ua)
    // ... 解 JSON, retry on 5xx
}
```

注意 multi-item 端點的回應結構與單一物品略有不同（會包成 `items` map），實作時要分支處理。

---

## 5. 灰機 wiki 爬蟲設計

### 5.1 用 MediaWiki API，而不是 HTML scraping

灰機 wiki 是標準的 MediaWiki 站台，**直接呼叫 API 拿 wikitext 是最穩定的方法**：

```
https://ff14.huijiwiki.com/api.php
  ?action=parse
  &page=筹备军需品列表
  &format=json
  &prop=wikitext
```

回傳的 `parse.wikitext.*` 是該頁面的原始 wiki 語法，內容大致長這樣（範例結構）：

```wikitext
==木工==
{| class="wikitable"
! 等級 !! 物品 !! 星號
|-
| 1 || {{物品图标|物品名|XXXXX}} || ★
|-
...
|}
```

關鍵：**`{{物品图标|名稱|id}}` 模板裡的 id 就是 FFXIV 官方 item ID，可以直接給 Universalis 用**，不需要再做中文名 → ID 對應。

### 5.2 解析策略

1. Regex 抽取所有 `{{物品图标\|([^|]+)\|(\d+)\}}` → 取出名稱與 itemID
2. 用標題（`==木工==`）切分區塊，標記所屬職業
3. 用表格行內的 `★` 標記 has_star
4. upsert 進 `items` 表

退路（若模板格式不規律）：改用 `prop=text` 拿渲染後 HTML，配 `goquery` 走 DOM。

### 5.3 觸發方式（v1：純手動）

軍需品總表是「半靜態資料」（FF14 改版才會變動），**v1 不做定時排程**：

- 第一次部署後，呼叫 `POST /api/v1/admin/scrape/wiki`（帶 admin token）做初始匯入
- 之後只在我手動發現遊戲改版、wiki 有更新時，再打一次同樣的 API
- 每次匯入都寫一筆 `scrape_jobs` 紀錄（含成功/失敗、解析到幾筆、diff 摘要），方便事後追蹤
- 解析器要設計成 **idempotent + upsert by item_id**，重複呼叫不會壞資料

#### 為什麼不做 cron？

- 軍需品總表 6 個月內幾乎不會變，每天打 wiki 30 次純粹是浪費
- 改成手動觸發後，「自動排程」這個技能還是會在 Universalis 價格更新那邊練到
- 換到的是更乾淨的責任分離：定時更新 = 動態資料；手動觸發 = 半靜態資料

#### 進階：自動偵測 wiki 變動（v2 可選）

若之後想自動化，建議用「便宜的偵測 + 昂貴的解析」雙層：

1. 每天打 MediaWiki `prop=revisions&rvprop=timestamp` 拿頁面最後修改時間（一次 request）
2. 比對 DB 上次匯入的 revision，**有變才**觸發完整 scrape

這比每天 full scrape 省得多，也是一個面試時可以拿出來講的設計決策。

---

## 6. 資料庫 Schema（PostgreSQL）

```sql
-- 物品總表（從 wiki 同步）
CREATE TABLE items (
    id           BIGINT PRIMARY KEY,                    -- FFXIV item ID
    name_cn      TEXT NOT NULL,                         -- 簡中名（來自灰機 wiki）
    name_tc      TEXT,                                  -- 繁中服遊戲內顯示名（來自 thewakingsands/ffxiv-datamining-tc CSV）
    name_en      TEXT,                                  -- 英文名（來自 xivapi/ffxiv-datamining CSV）
    level        INT  NOT NULL,
    category     TEXT NOT NULL,                         -- '軍需品' | '補給品' | '希少品'
    job          TEXT,                                  -- 'CRP'..'CUL'，補給品為 NULL
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_items_job_level ON items(job, level);

-- 市場快照（從 Universalis 同步）
CREATE TABLE market_snapshots (
    id                    BIGSERIAL PRIMARY KEY,
    item_id               BIGINT NOT NULL REFERENCES items(id),
    world_or_dc           TEXT   NOT NULL,              -- 'Aegis' | 'Mana' ...
    min_price_nq          INT,
    min_price_hq          INT,
    current_avg_price     NUMERIC(12,2),
    regular_sale_velocity NUMERIC(10,4),                -- 日均銷量
    nq_sale_velocity      NUMERIC(10,4),
    hq_sale_velocity      NUMERIC(10,4),
    units_for_sale        INT,
    units_sold            INT,
    last_upload_time      TIMESTAMPTZ,
    fetched_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_snap_item_world_fetched
    ON market_snapshots(item_id, world_or_dc, fetched_at DESC);

-- View：每個 (item, world) 的最新一筆快照
CREATE VIEW latest_market AS
SELECT DISTINCT ON (item_id, world_or_dc) *
FROM market_snapshots
ORDER BY item_id, world_or_dc, fetched_at DESC;

-- 排程作業記錄
CREATE TABLE scrape_jobs (
    id           BIGSERIAL PRIMARY KEY,
    job_type     TEXT NOT NULL,                         -- 'wiki_items' | 'universalis_prices'
    status       TEXT NOT NULL,                         -- 'running' | 'success' | 'failed'
    items_count  INT,
    error        TEXT,
    started_at   TIMESTAMPTZ NOT NULL,
    finished_at  TIMESTAMPTZ
);
```

用 `golang-migrate` 管 migration 檔案，放在 `apps/ff14-marketwatch/migrations/`。

---

## 7. HTTP API 設計

走 RESTful 風格，用 `chi` router。建議同時提供 `openapi.yaml` —— **面試時這份規格本身就是加分項**。

```
GET  /api/v1/items                        # 物品總表（可帶 ?job=CRP&minLevel=80）
GET  /api/v1/items/{id}                   # 單一物品詳情 + 最新價格
GET  /api/v1/items/{id}/history?days=7    # 該物品在繁中服的歷史快照
GET  /api/v1/dashboard                    # 「今日推薦」：依市場營業額排序的物品清單
                                          #   revenue = max(min_price_nq × nq_velocity, min_price_hq × hq_velocity); 未含成本，非真實 ROI
                                          #   預設聚合繁中服 DC；可選 ?world=陸行鳥的某個world
                                          #   v1 不含星號加成（has_star 已移除）
POST /api/v1/admin/scrape/wiki            # 手動觸發 wiki 重抓（加 admin token）
POST /api/v1/admin/scrape/prices          # 手動觸發價格更新（加 admin token）
GET  /api/v1/admin/jobs?limit=20          # 看最近的 scrape_jobs 紀錄
```

> 沒有 `/api/v1/worlds` 端點：v1 範圍限定繁中服，world 清單寫死在設定檔，不對外暴露。

回應統一格式：

```json
{
  "data": { ... },
  "meta": { "fetched_at": "2026-05-28T...", "stale": false }
}
```

「stale」由 `latest_market.fetched_at` 與當前時間差判斷（例如 > 2 小時即標 stale）。

---

## 8. 排程器設計

兩種可行方式，依部署偏好擇一：

### 方案 A：單一 binary 內建 cron（推薦給 side project）

`apps/ff14-marketwatch/cmd/api/main.go` 同時跑 HTTP server 與 `robfig/cron` scheduler：

```go
c := cron.New()
c.AddFunc("*/30 * * * *", priceJob.RunAll)    // 每 30 分鐘更新繁中服各 world 的價格
c.Start()
// Wiki scrape 不註冊到 cron；由 POST /api/v1/admin/scrape/wiki 觸發
```

優點：單一 process、單一 Dockerfile、單一 fly.io app，部署最簡單。
缺點：scale out 時要用 distributed lock（用 PostgreSQL `pg_try_advisory_lock` 即可）。

### 方案 B：獨立 scheduler binary

`cmd/scheduler/main.go` 自成一支 process，與 `cmd/api/main.go` 分開部署。
適合之後規模變大、想用 Kubernetes CronJob。**初期不需要**。

---

## 9. 前端方案選擇

身為「找工作的軟體工程師」，前端的選擇主要看你想 demo 什麼：

| 方案 | 適用情境 | 你 demo 的能力 |
|---|---|---|
| **Next.js + TanStack Query**（推薦） | 想秀全端能力 | Go API design + React/SSR + 型別整合（OpenAPI → TS client） |
| SvelteKit | 想差異化 | 同上但 Svelte 生態 |
| Go + htmx + templ | 想秀 Go 純度 | Single binary 部署、低複雜度的後端模板渲染 |

無論哪個方案，**最少要有的頁面**：

1. `/` 首頁：選 World/DC → 顯示今日 revenue 排行榜（卡片或表格；v1.x 才有真實 ROI，見 §13.6）
2. `/items/[id]`：物品詳情、價格走勢圖（recharts / chart.js）、近期成交
3. `/about`：技術棧介紹（給面試官看）

---

## 10. 開發里程碑（建議排程）

| 階段 | 內容 | 預估工時 |
|---|---|---|
| **M0** 環境 | 建立 monorepo、go.work、docker-compose、把 urlshortener 搬進來 | 4–6h |
| **M1** Universalis client | 寫 client、批次 fetch、單元測試（用 httptest 假 server） | 6–8h |
| **M2** Wiki scraper | MediaWiki API、wikitext 解析、upsert、admin API 觸發、scrape_jobs 紀錄 | 6–8h |
| **M3** API server | chi handler、repository、service 層、`/dashboard` 端點 | 8–10h |
| **M4** Scheduler | 整合 cron、advisory lock、scrape_jobs 紀錄 | 4h |
| **M5** 前端 | Next.js 三頁面、OpenAPI codegen | 12–16h |
| **M6** 部署 | Dockerfile、fly.io 部署、CI 跑 lint+test | 6h |
| **M7** Portfolio 加分 | README 寫架構決策（ADR）、加 integration test | 4–6h |

**總計 ~50–65h**，週末 side project 大約 1.5 個月可上線。

---

## 11. 給面試官看的加分項清單

- [ ] **架構決策記錄（ADR）**：在 `docs/adr/` 寫下「為何選 go.work 而不是 single module」「為何選 PostgreSQL 而不是 SQLite」
- [ ] **OpenAPI 規格 + 自動生成 TS client**：展現 API-first 思維
- [ ] **integration test 用 `testcontainers-go`**：證明會寫真正的測試
- [ ] **CI matrix**：urlshortener 與 ff14-marketwatch 平行 lint/test
- [ ] **觀察性**：基本的 `/metrics` 端點（prometheus client_golang）
- [ ] **rate limit 與 retry 的設計討論**：在 README 描述 trade-off
- [ ] **部署在公開網址**：fly.io 免費額度即可，履歷直接附連結
- [ ] **README 包含一張架構圖**：用 mermaid 畫，GitHub 直接渲染

---

## 12. 已知風險與對策

| 風險 | 對策 |
|---|---|
| 灰機 wiki 模板格式改變 | 由於 wiki scrape 改成手動觸發，影響範圍只在我主動匯入時；解析失敗即回傳錯誤、不覆蓋既有資料；單元測試固定一份 fixture wikitext |
| Universalis 偶發 5xx 或維護 | client 內建指數退避；失敗的 (item, world) 標記為下次優先重試 |
| 中文物品名與 FFXIV 官方 ID 對不上 | 直接用 wiki 模板內 ID，不做名稱比對 |
| 排程 worker 在多 instance 部署重複跑 | PostgreSQL `pg_try_advisory_lock(<job_id>)` |
| 累積太多 snapshot 撐爆 DB | 每月跑一次 retention job：>30 天的資料降取樣為每日 1 筆 |
| 今日 ★ 物品 wiki 拿不到 | v1 不處理；v1.x 評估 Dalamud plugin 或社群每日清單另開 `daily_supply_quest` 表 |

---

## 13. 爬蟲深度延伸（可選 v1.x 擴張）

由於 v1 範圍縮小（繁中服 only、wiki 手動觸發），爬蟲技術深度可以從這幾個方向補回來，
任何一個都比「每天定時抓同一份總表」更有實質學習價值與 portfolio 賣點：

### 13.1 個別物品頁深爬
- 總表抓到 itemID 後，順便去爬每個物品的子頁面
  （`https://ff14.huijiwiki.com/wiki/{物品名}`）
- 取得：英文名、圖示 URL、製作配方、所需素材、NPC 採購價
- 練到：**並發控制（worker pool）**、**斷點續爬**、**圖遍歷**、**fan-out 限速**
- DB schema 新增 `item_details` 表存深爬結果

### 13.2 差異偵測（diff detection）
- 手動觸發 scrape 時，先解析到 in-memory，與 DB 既有資料 diff
- 回傳「新增 N 筆 / 移除 M 筆 / 變更 K 筆」報告
- 練到：**content hashing**、**變更追蹤**、**乾淨的 diff 演算法**
- 可加 `scrape_jobs.diff_summary JSONB` 欄位保存歷次變更

### 13.3 多來源整合
- 除了灰機 wiki，再從 [XIVAPI](https://v2.xivapi.com/) 抓一份英文物品名/圖示
- 兩邊資料 cross-check，不一致時記錄到 alert 表
- 練到：**多來源資料整合**、**衝突解決策略（last-write-wins / source-of-truth）**、
  **fallback 設計**

### 13.4 擴展到籌備補給品列表
- 採集職業（採礦、園藝、捕魚）有另一份
  [籌備補給品列表](https://ff14.huijiwiki.com/wiki/%E7%AD%B9%E5%A4%87%E8%A1%A5%E7%BB%99%E5%93%81%E5%88%97%E8%A1%A8)
- 結構類似但模板可能略有差異
- 驗證你的 parser 抽象設計是否乾淨（如果要為新頁面複製大量程式碼，就是設計沒做好）
- 練到：**parser 介面抽象**、**策略模式（strategy pattern）**

### 13.5 自動偵測 wiki 改版（可搭配 13.2）
- 每天打一次 MediaWiki `prop=revisions&rvprop=timestamp`（極輕量）
- 比對最後修改時間，**有變才**觸發 full scrape
- 練到：**ETag/Last-Modified 風格的條件式抓取**、**降低被爬目標負擔的禮儀**

### 13.6 Recipe-based 真實 ROI 計算（v1.x）

v1 dashboard 的 `revenue` 只是售價×銷量的單日營業額，未扣除製作成本，**不是真實 ROI**。v1.x 加入：
- Recipe 爬蟲：從 xivapi/ffxiv-datamining 的 `Recipe.csv` 拉「物品 → 素材」對應
- 新 DB 表 `recipes(item_id, ingredient_id, quantity)`
- 素材成本遞迴計算：對 craftable item，cost = sum(ingredient.min_price × quantity)；ingredient 本身若也是 craftable 就遞迴展開
- 真實 ROI = (sell_price - cost) ÷ cost
- 跟 revenue 並列回給前端

練到：tree traversal、cache memoization、批次價格查詢、跨資料源 join（wiki items × datamining recipes × Universalis prices）。

> 建議先把 v1（M0~M7）做完並上線，再從上面挑 1~2 項做為 v1.1 的擴張題目，
> 履歷上「v1 → v1.1」的增量設計本身就是個敘事點。

---

## 14. 下一步建議

1. 先把 urlshortener 搬進新 monorepo 結構，確認 `go.work` 與 docker-compose 跑得起來
2. 寫 Universalis client（最快有產出），單元測試覆蓋 happy path 與 5xx 退避
3. 寫 wiki scraper，先 dump wikitext 到 fixture，用 fixture 驅動測試
4. API server + 一個極簡的 HTML 頁面（即使是 `html/template`）先把 end-to-end 打通
5. 最後再換成 Next.js 美化

如果你之後要我幫忙先寫某個模組（例如 Universalis client 骨架、go.work 初始化、或 docker-compose），跟我說一聲就直接開始寫。
