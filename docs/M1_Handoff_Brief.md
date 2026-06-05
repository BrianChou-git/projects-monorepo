# M1 Hand-off Brief: Universalis Client + httpclient package

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **前置閱讀**：`CLAUDE.md`（強制）、`docs/FF14_MarketWatch_Plan.md` 第 4 節（Universalis API 整合設計）。
> **完成定義**：交付一支 `feat/m1-universalis-client` PR，CI 全綠、驗收條件全部 ✓ + 結果貼出。

---

## 1. 目標

讓 `ff14-marketwatch` 能：

1. 用 Go client 批次查詢 Universalis API，取得**繁中服**指定物品的當前最低價與日均銷量
2. 自動處理 rate limit（不打爆 Universalis）與 5xx retry（自動重試 transient 錯誤）
3. 透過完整的 httptest mock 單元測試證明上述行為正確

成果是「下游 M2/M3 可以直接拿來呼叫的乾淨 client」，**不需要**整合 DB、不需要 HTTP handler、不需要排程器。

---

## 2. 範圍

### 2.1 In scope

| 路徑 | 內容 |
|---|---|
| `packages/httpclient/` | 共用 HTTP client wrapper（retry + rate limit + User-Agent） |
| `apps/ff14-marketwatch/internal/universalis/` | Universalis-specific client、response types、繁中服 DC/world 常數 |
| `apps/ff14-marketwatch/internal/config/config.go` | 補上 envconfig 結構（Port、UniversalisUserAgent、UniversalisRPS、AdminToken 等） |
| `apps/ff14-marketwatch/cmd/api/main.go` | 載入 config、初始化 client，但只暴露 `/health` 與 `/api/v1/debug/universalis?ids=...` 一個 debug endpoint 給人肉驗證 |
| `apps/ff14-marketwatch/go.mod` | 補上 chi、pgx、envconfig、godotenv、go-retry、x/time 等依賴 |

### 2.2 Out of scope（**不要做**）

- DB schema / migrations / sqlc query
- chi router 完整 routing 與 middleware（M3 才做）
- Wiki scraper（M2）
- Scheduler / cron（M4）
- 任何 admin token 認證的真正實作（M3）
- 動 urlshortener 任何程式碼
- 動其他 packages 的 stub（logger、config、database 等其他三個維持 stub）

---

## 3. 設計細節

### 3.1 `packages/httpclient/`

API surface（請至少實作這些；命名可以調整但語意要對）：

```go
package httpclient

type Config struct {
    UserAgent       string         // 必填
    Timeout         time.Duration  // 預設 15s
    RateLimit       rate.Limit     // 預設 20/s
    Burst           int            // 預設 5
    MaxRetries      int            // 預設 3
    InitialBackoff  time.Duration  // 預設 500ms（指數退避起始值）
}

type Client struct { /* 內部欄位 */ }

func New(cfg Config) *Client

// Do 是核心方法：
// - 套用 rate limiter（Wait 阻塞直到拿到 token，可被 ctx 取消）
// - 自動加上 User-Agent
// - 對 5xx 與網路錯誤指數退避重試（最多 MaxRetries 次）
// - 4xx 不重試（直接回傳）
// - 2xx 直接回傳
func (c *Client) Do(ctx context.Context, req *http.Request) (*http.Response, error)

// GetJSON 是高階方便函式：建 GET request → Do → 解 JSON → 回傳
func (c *Client) GetJSON(ctx context.Context, url string, out any) error
```

依賴：
- `golang.org/x/time/rate`
- `github.com/sethvargo/go-retry`（urlshortener 已用，沿用一致）

錯誤類型：用 `errors.New` + `fmt.Errorf` + `%w` 包裝即可；或定義一個 sentinel `ErrRateLimited` / `ErrServer5xx`（推薦，下游好判斷）。

測試（`httpclient_test.go`）至少要覆蓋：
1. Happy path（200 回應正常解 JSON）
2. 5xx 自動重試 N 次後成功
3. 5xx 重試耗盡後回傳錯誤
4. 4xx 不重試
5. Rate limiter 真的限速（送 10 個 request、Limit=5/s，總耗時應 > 1s）
6. Context cancel 中斷 Wait
7. User-Agent header 真的有送出去

### 3.2 `apps/ff14-marketwatch/internal/universalis/`

```
universalis/
├── client.go      # 包 httpclient.Client，提供 Universalis-specific 方法
├── types.go       # 回應 struct（Current, Listing, Sale, MultiItemResponse 等）
├── world.go       # 繁中服 DC 與 worlds 常數
└── client_test.go # 用 httptest.NewServer mock Universalis
```

#### Client API

```go
type Client struct { /* 含 *httpclient.Client 與 baseURL */ }

func New(httpClient *httpclient.Client) *Client

// FetchSingle 取單一物品在指定 world 或 DC 的當前市場資料
func (c *Client) FetchSingle(ctx context.Context, worldOrDC string, itemID int) (*CurrentResponse, error)

// FetchMulti 批次取多個物品（會自動每 100 個切一批）
// 回傳 map[itemID]CurrentResponse；解析不到的 itemID 不會出現在 map 中
func (c *Client) FetchMulti(ctx context.Context, worldOrDC string, itemIDs []int) (map[int]*CurrentResponse, error)

// FetchDataCenters 取 Universalis 認識的所有 DC（M1 用來 discovery）
func (c *Client) FetchDataCenters(ctx context.Context) ([]DataCenter, error)
```

#### `types.go`

至少要有的欄位（對應 Universalis 真實回應；可以加更多，但這幾個是 M3 dashboard 一定要用到的）：

```go
type CurrentResponse struct {
    ItemID                int     `json:"itemID"`
    WorldID               int     `json:"worldID,omitempty"`
    WorldName             string  `json:"worldName,omitempty"`
    LastUploadTime        int64   `json:"lastUploadTime"`         // ms epoch
    MinPrice              int     `json:"minPrice"`
    MinPriceNQ            int     `json:"minPriceNQ"`
    MinPriceHQ            int     `json:"minPriceHQ"`
    CurrentAveragePrice   float64 `json:"currentAveragePrice"`
    RegularSaleVelocity   float64 `json:"regularSaleVelocity"`
    NqSaleVelocity        float64 `json:"nqSaleVelocity"`
    HqSaleVelocity        float64 `json:"hqSaleVelocity"`
    UnitsForSale          int     `json:"unitsForSale"`
    UnitsSold             int     `json:"unitsSold"`
    Listings              []Listing
    RecentHistory         []Sale  `json:"recentHistory"`
}

type Listing struct {
    PricePerUnit int  `json:"pricePerUnit"`
    Quantity     int  `json:"quantity"`
    HQ           bool `json:"hq"`
    // 其他欄位視需要補
}

type Sale struct {
    PricePerUnit int   `json:"pricePerUnit"`
    Quantity     int   `json:"quantity"`
    HQ           bool  `json:"hq"`
    Timestamp    int64 `json:"timestamp"` // sec epoch
}

// 多物品端點的 wrapper response
type MultiItemResponse struct {
    Items            map[string]CurrentResponse `json:"items"`            // key 是 itemID string
    UnresolvedItems  []int                      `json:"unresolvedItems"`
}

type DataCenter struct {
    Name    string   `json:"name"`
    Region  string   `json:"region"`
    Worlds  []int    `json:"worlds"`   // world IDs
}
```

⚠️ **重要**：Universalis 對「單一 itemID」與「多個 itemID」的回應結構**不一樣**。
- 單一：直接回 `CurrentResponse`
- 多個：回 `MultiItemResponse`（items 是 map）

`FetchMulti` 內部要呼叫多 ID 端點並解 `MultiItemResponse`，再轉成 `map[int]*CurrentResponse` 給呼叫方。

#### `world.go`

⚠️ **STEP 0 Discovery 結果決定這個檔案的內容**（見 §4 Step 0）。

預期長相：

```go
package universalis

// 繁中服 DC 名稱（Universalis API 接受的 path segment）
const DataCenterChocobo = "Chocobo" // 或 "陸行鳥"，看 discovery 結果

// 繁中服 DC 下的所有 worlds（Universalis API 接受的 path segment）
var ChocoboWorlds = []string{
    // 由 Step 0 discovery 填入
}
```

### 3.3 `apps/ff14-marketwatch/internal/config/`

把 stub 換成真實 envconfig 結構：

```go
package config

import (
    "github.com/joho/godotenv"
    "github.com/kelseyhightower/envconfig"
)

type Config struct {
    Port                 string  `envconfig:"PORT" default:"8081"`
    DatabaseURL          string  `envconfig:"DATABASE_URL"`                       // M1 不一定用到，先不 required
    UniversalisBaseURL   string  `envconfig:"UNIVERSALIS_BASE_URL" default:"https://universalis.app"`
    UniversalisUserAgent string  `envconfig:"UNIVERSALIS_USER_AGENT" required:"true"`
    UniversalisRPS       float64 `envconfig:"UNIVERSALIS_RPS" default:"20"`
    UniversalisBurst     int     `envconfig:"UNIVERSALIS_BURST" default:"5"`
    AdminToken           string  `envconfig:"ADMIN_TOKEN" default:"dev-admin-token"`
}

func Load() (*Config, error) {
    _ = godotenv.Load()
    var c Config
    if err := envconfig.Process("", &c); err != nil {
        return nil, err
    }
    return &c, nil
}
```

並更新 `.env.example` 把這些變數寫上。

### 3.4 `apps/ff14-marketwatch/cmd/api/main.go`

擴充 main：載入 config、建 httpclient、建 universalis client、加一個 debug endpoint 給人肉驗證 client 真的能跑。

```go
func main() {
    slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

    cfg, err := config.Load()
    if err != nil { slog.Error("config", "err", err); os.Exit(1) }

    hc := httpclient.New(httpclient.Config{
        UserAgent: cfg.UniversalisUserAgent,
        RateLimit: rate.Limit(cfg.UniversalisRPS),
        Burst:     cfg.UniversalisBurst,
    })
    uc := universalis.New(hc)

    mux := http.NewServeMux()
    mux.HandleFunc("GET /health", healthHandler)
    mux.HandleFunc("GET /api/v1/debug/universalis", debugUniversalisHandler(uc))

    slog.Info("starting", "port", cfg.Port)
    if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
        slog.Error("server", "err", err); os.Exit(1)
    }
}

// debugUniversalisHandler 是 M1 的人肉驗證 endpoint，M3 會被正式 dashboard 取代
// GET /api/v1/debug/universalis?world=Chocobo&ids=5057,5058
func debugUniversalisHandler(uc *universalis.Client) http.HandlerFunc { ... }
```

---

## 4. 執行步驟

### Step 0 — Discovery（繁中服真實狀況確認）

**這一步是 must-do、決定後面工作能不能跑**。在開始寫程式前，先驗證 Universalis 有繁中服資料：

```bash
# 1. 看所有 DC，找繁中服
curl -A "ff14-marketwatch/0.1 (discovery)" \
  https://universalis.app/api/v2/data-centers | jq

# 2. 看所有 world，對照 DC ID 找出繁中服 DC 下的 worlds
curl -A "ff14-marketwatch/0.1 (discovery)" \
  https://universalis.app/api/v2/worlds | jq

# 3. 找到繁中服 DC 名稱後，用一個已知物品試打（5057 = 風之碎晶，所有伺服器都有）
curl -A "ff14-marketwatch/0.1 (discovery)" \
  "https://universalis.app/api/v2/<繁中服DC名>/5057" | jq
```

**判斷結果：**

| 情境 | 處理 |
|---|---|
| ✅ 找到繁中服 DC（如 "Chocobo" / "Materia" / "Asian" 之類），且試打有資料 | 把 DC 名稱與 worlds 填入 `world.go`，繼續 Step 1 |
| ⚠️ 找到 DC 但 `hasData: false` 或 `listings: []` | 仍可繼續（資料偶爾為空是正常），但在 PR description 註記「繁中服資料覆蓋率待觀察」 |
| ❌ 完全找不到繁中服 / DC 試打 404 | **停止 M1，回報使用者**：「Universalis 似乎沒有繁中服資料，需要決定 fallback（改用日服？改用其他 API？）」 |

把 discovery 結果存成 `docs/M1_Discovery.md`（簡短 1 頁即可）— 列出找到的 DC、worlds、與一筆範例物品的回應截圖（JSON 片段），給未來自己與 reviewer 看。

### Step 1 — 開 feature branch

```bash
cd D:\ForCoding\GoProject\src\projects-monorepo
git checkout main && git pull
git checkout -b feat/m1-universalis-client
```

### Step 2 — 實作 `packages/httpclient/`

按 §3.1 的 API surface 寫 `client.go` + `client_test.go`。先 RED（寫測試先 fail）→ GREEN（補實作通過）→ REFACTOR（清乾淨）。

每完成一個小段就 commit：
```bash
git add packages/httpclient
git commit -m "feat(httpclient): add basic Do with rate limiter"
git commit -m "feat(httpclient): add 5xx retry with exponential backoff"
git commit -m "test(httpclient): cover rate limit and retry edge cases"
```

### Step 3 — 實作 `apps/ff14-marketwatch/internal/universalis/`

按 §3.2 寫 `types.go` → `client.go` → `world.go`（填 Step 0 discovery 結果）→ `client_test.go`。

`client_test.go` 至少覆蓋：
1. `FetchSingle` happy path（mock server 回固定 JSON）
2. `FetchMulti` 自動切批次（送 250 個 ID，mock server 應該收到 3 個 request：100+100+50）
3. `FetchMulti` 部分 unresolvedItems 的處理
4. 5xx retry（透過 mock server 前 N 次回 503 後回 200）
5. `FetchDataCenters` happy path

### Step 4 — 補 `internal/config/` 與 `cmd/api/main.go`

按 §3.3、§3.4 改。

### Step 5 — 補 `go.mod` 依賴

```bash
cd apps/ff14-marketwatch
go get github.com/go-chi/chi/v5  # main.go 用不到也先帶上，M3 會用
go get github.com/jackc/pgx/v5    # 同上
go get github.com/joho/godotenv
go get github.com/kelseyhightower/envconfig
go get github.com/sethvargo/go-retry
go get golang.org/x/time
go mod tidy
cd ../..
go work sync
```

### Step 6 — 本機驗證

```bash
# 在 monorepo 根目錄
make build                         # 兩個 app 都要 build 過
make test                          # 兩個 app 都要 test 全綠
make lint                          # golangci-lint 全綠

# 起服務
make dev-up
sleep 5
curl http://localhost:8081/health
curl "http://localhost:8081/api/v1/debug/universalis?world=<DC名>&ids=5057"
# 預期回 JSON，含 itemID, minPrice, regularSaleVelocity
make dev-down
```

### Step 7 — push 與開 PR

```bash
git push -u origin feat/m1-universalis-client
gh pr create --fill --base main \
  --title "feat: M1 Universalis client + httpclient package"
```

PR description 用 `.github/pull_request_template.md` 範本，務必填：
- 影響範圍勾 `apps/ff14-marketwatch` 與 `packages/httpclient`
- 測試方式貼出 §5 acceptance criteria 的執行結果

確認 CI (`ff14-marketwatch CI`) 全綠後，**等使用者 review 與 merge**，不要自己 merge。

---

## 5. Acceptance Criteria（PR 內請逐項貼結果）

### 5.1 Discovery
- [ ] `docs/M1_Discovery.md` 存在，內含繁中服 DC 名稱、worlds 清單、與一筆 5057 物品的 Universalis 回應範例

### 5.2 程式碼結構
- [ ] `packages/httpclient/client.go` 與 `client_test.go` 存在
- [ ] `apps/ff14-marketwatch/internal/universalis/{client,types,world,client_test}.go` 存在
- [ ] `apps/ff14-marketwatch/internal/config/config.go` 已從 stub 換成完整 envconfig 結構
- [ ] `apps/ff14-marketwatch/.env.example` 包含所有新環境變數

### 5.3 編譯與測試
- [ ] `make build` 成功（貼 exit code）
- [ ] `make test` 全綠（貼測試輸出最後 20 行）
- [ ] `make lint` 無錯（貼結果）
- [ ] `packages/httpclient` 測試覆蓋率 ≥ 80%（`go test -cover ./packages/httpclient/...`）
- [ ] `apps/ff14-marketwatch/internal/universalis` 測試覆蓋率 ≥ 75%

### 5.4 真實 API 驗證
- [ ] `make dev-up` 成功，兩個 service 都 healthy
- [ ] `curl http://localhost:8081/api/v1/debug/universalis?world=<DC>&ids=5057` 回傳合理 JSON
- [ ] 至少看到一個物品的 `minPrice` 與 `regularSaleVelocity` 是有數字的（非 0）

### 5.5 PR
- [ ] 已開 PR、CI 全綠
- [ ] PR description 填完整、上面所有條件勾完並貼證據

---

## 6. 不要做（重申）

- ❌ 不要動 urlshortener
- ❌ 不要寫 wiki scraper（M2）
- ❌ 不要建 items / market_snapshots 表（M2/M3）
- ❌ 不要做完整 admin auth（M3）
- ❌ 不要實作其他 packages stub（logger / config / database 維持空 stub）
- ❌ 不要直接 push main
- ❌ 不要 merge 自己的 PR

---

## 7. 風險與升級時機

| 訊號 | 處理 |
|---|---|
| Step 0 discovery 發現 Universalis 沒繁中服資料 | 停止、回報使用者、不要繼續寫 client |
| `go get` 拉不到套件（網路 / 代理） | 紀錄錯誤訊息、回報，不要為了繞過去而 vendor 或改 GOPROXY |
| CI 一直紅但本機綠 | 仔細比對 CI Go 版本與本機；常見原因是 lint 規則差異 |
| 寫到一半發現 §3 API 設計不順 | **小幅調整可以**，但要在 PR description 註記「偏離 brief 的地方」與原因 |
| 工時超過預估 8h 的 2x | 暫停、回報使用者，重新評估範圍 |

---

## 8. 完成後請回報

在 PR description 與最終訊息中包含：

1. PR URL
2. §5 全部 checklist 結果
3. 任何偏離 brief 的決策與理由
4. M1 過程中發現需要回填到 CLAUDE.md 或 plan 文件的事項
5. 建議的 M2（Wiki scraper）優先級調整（若有）
