# CLAUDE.md — projects-monorepo 協作指引

> 這份文件提供 Claude 理解本 monorepo 所需的完整背景，
> 包含執行環境、架構決策、里程碑狀態、技術棧與協作規範。
> 詳細策略規格見 `docs/FF14_MarketWatch_Plan.md`，各 M-stage 執行紀錄見 `docs/M*_Handoff_Brief.md`。

---

## 執行環境

**你正在以 Claude Code 執行，跑在使用者的 Windows 機器上、Git Bash 環境內。**

這代表：

- **你有真實的 shell**：可以直接執行 `go build`、`go test`、`docker compose up`、`make`、`git`、`gh`，結果就是在使用者本機上跑的真結果（不是 sandbox 內的模擬）
- **你能直接操作 git**：branch、commit、push 都可以動，但**永遠走 PR 流程，不可直接 push main**
- **你能用 `gh` CLI**：開 PR、看 CI 狀態、加 reviewer。範例：`gh pr create --fill --base main`
- **檔案改動立即生效**：沒有 sandbox/host 同步問題；你寫的就是使用者下一秒會看到的
- **驗收命令真的要跑**：所有 brief 裡的「acceptance criteria」你必須實際執行並貼結果，不能只看檔案存在就打勾

### Windows 環境注意

- **Shell 是 Git Bash**：Makefile 與 `cd a && cd b` 風格指令都能用；不要混用 PowerShell 語法
- **Docker Desktop 必須先開**：跑 `docker compose up` 前確認 Docker Desktop 已啟動，否則會卡住
- **路徑分隔符**：Go、Docker、git 都接受 `/`；Windows-only 工具才需要 `\`。優先用 `/`
- **EOL**：repo 應該維持 LF（`.gitattributes` 若沒設定可考慮加 `* text=auto eol=lf`）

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

### Monorepo Docker / workspace-local module 模式（加新 app 或讓既有 app 依賴新 package 時必看）

當 app 引用 `packages/*` 內的 workspace-local module 時，**一定要**做兩件事，否則 `docker build` 與 `go build` 在乾淨環境會失敗：

**1. app 自己的 `go.mod` 加 `replace` directive 指向相對路徑：**

```
replace github.com/BrianChou-git/projects-monorepo/packages/<pkg> => ../../packages/<pkg>
```

原因：Go workspace（`go.work`）在 IDE 與 `go work sync` 階段有效，但 `go build` 在 module-only mode（包含 Docker build）會 fall back 讀 `go.mod`。沒有 replace，Go 會試著去 module proxy 抓不存在的版本而炸掉。

**2. Dockerfile 改用 monorepo root 作為 build context、設 `GOWORK=off`：**

```dockerfile
FROM golang:1.25-alpine AS builder
WORKDIR /monorepo
# 列出此 app 依賴的所有 workspace packages
COPY packages/<pkg>/        packages/<pkg>/
COPY apps/<your-app>/       apps/<your-app>/
WORKDIR /monorepo/apps/<your-app>
ENV GOWORK=off
RUN go mod download && go build -o server ./cmd/api/
```

並在 `docker-compose.yml` 對該 service 設：

```yaml
build:
  context: .
  dockerfile: apps/<your-app>/Dockerfile
```

**參考實作**：`apps/ff14-marketwatch/Dockerfile` 與 `apps/ff14-marketwatch/go.mod`（M1 時建立）。

### Go 開發踩坑備忘（累積中）

各 M-stage 真實踩到的坑，下次省時間：

**`go:embed` 不能用 `..`**（M3a）
`//go:embed` 路徑不能往上跳目錄。如果 main.go 想 embed 上層的資源（例如 `internal/db/migrations/*.sql`），把 embed 寫在 **跟資源同層 package 的檔案內**（例如 `internal/db/migrations_embed.go` 暴露 `db.MigrationsFS`），main.go 引用 `db.MigrationsFS` 即可。

**Docker `GOWORK=off` 後加新 dep 一定要 `go mod tidy`**（M3a）
Dockerfile 用 `GOWORK=off` 走 module-only mode（必要：見上面 Docker pattern 段落）。這個 mode 下 `go build` 需要 `go.sum` 含**所有 indirect deps** 的 checksum。加新 direct dep 後在 push 前一定要跑：
```
cd apps/<your-app> && go mod tidy
git diff go.sum  # 看 indirect deps 是否有補上
```
否則 Docker build 會在你看不到的 CI / production 環境炸。

**goose `SetBaseFS` 後的 dir 參數是 FS 內路徑**（M3a）
```go
goose.SetBaseFS(db.MigrationsFS)            // FS root 是 internal/db/
goose.Up(sqlDB, "migrations")                // ✓ 路徑是 FS 內的 "migrations"
goose.Up(sqlDB, "internal/db/migrations")    // ✗ 會找不到
```
原因：`embed.FS` 的路徑是相對於 embed 那個 `.go` 檔所在的 package directory。

**sqlc 的 `*db.Queries` 是 concrete type，testability 要抽 interface**（M3a）
sqlc generate 出來的 `*db.Queries` 沒有 interface，直接傳給 service 函式會讓 unit test 必須用真實 DB。解法：在 service 層**只宣告該函式真正用到的方法**為小型 interface：
```go
// translation/sync.go
type ItemUpdater interface {
    ListAllItems(ctx context.Context) ([]db.Item, error)
    UpdateItemTranslation(ctx context.Context, arg db.UpdateItemTranslationParams) error
}
func FetchAndSync(ctx context.Context, q ItemUpdater, ...) { ... }
```
`*db.Queries` 自然滿足這個 interface（Go 是 structural typing），call site 不用改；unit test 可用 mock 達高 coverage。**不要為了 DRY 把所有 sqlc 方法包成一個大 interface** —— 各 service 自己定義所需子集才符合 ISP（介面隔離）。

**同原則也適用 handler 層**（M3c）：M3c 的 `AdminHandler` 接受 `scraperSvc` interface（4 個方法 ScrapeWiki / ScrapePrices / SyncTranslations / ListJobs）而非 concrete `*service.ScraperService`，讓 handler unit test 可以 mock service 不需起真實 DB。`*service.ScraperService` 自然滿足 interface、call site 零成本。把這條 ISP pattern 視為「跨層 mocking 的標準做法」：sqlc → service interface、service → handler interface。

**第三個應用：web handler 層**（M5a）：M5a 的 `WebHandler` 同樣只宣告子集 interface —— `dashboardGetter`（只 `Get`）與 `itemLister`（只 `List`）而非 concrete `*service.DashboardService` / `*service.ItemService`，smoke test 可注入 fake 不起 DB。M5b 再加 `itemDetailService`（`Get` + `History`）與 `jobLister`（`ListJobs`）。**規則定型**：每新增一層(sqlc → service → handler → web handler)都在「呼叫端」package 內宣告自己用到的最小 interface，不共用大 interface、不從被呼叫端 export。

**`go get` 在 workspace 模式下不會更新 app 的 `go.mod`**（M3b）
Go workspace（`go.work`）模式下執行 `go get github.com/foo/bar` 只更新 workspace-level 的 `go.sum`，**不會**自動把它寫進個別 app 的 `go.mod` require 區塊。結果是 IDE/`go build`（workspace mode）正常，但 `GOWORK=off go build`（CI / Docker）找不到這個 import 而失敗。加新外部 dep 時：手動編輯 `apps/<app>/go.mod` 的 `require` 區塊，再跑 `cd apps/<app> && go mod tidy` 補上 indirect deps 與 checksum。不要只依賴 `go get` 或 `go work sync`。

> （M5a 補充）`github.com/a-h/templ` 是用 `go get` 引入的外部 dep，同樣踩這條：workspace mode 下 IDE / `go build` 正常，但 `GOWORK=off`（Docker / CI）會找不到。引入 templ（或任何前端相關 Go dep）後一律 `cd apps/ff14-marketwatch && go mod tidy` 再 push。

**sqlc 對 NUMERIC 計算欄位的型別推斷不穩定**（M3b）
sqlc v1.31.0 對 `SELECT (numeric_col1 * numeric_col2)` 這類計算欄位型別推斷不穩定，可能產生 `int32` 或 `interface{}`，導致 runtime 掃描 NUMERIC 值時失敗（M3b 的 `GetDashboardRevenue` 踩到）。處理策略：避免在 sqlc query 的 SELECT 中放複雜 NUMERIC 計算；改在 Go service 層計算，或把結果 `::float8` cast（sqlc 可正確推斷為 `float64`）。SQL 的 `ORDER BY` 仍可保留 NUMERIC 計算表達式（不需要 SELECT 它）。

**`chiMiddleware.RealIP` 已 deprecated，新 chi router 不要加**（M3b）
`go-chi/chi/v5` 的 `middleware.RealIP` 因 IP spoofing 安全疑慮被標記為 deprecated（staticcheck SA1019 會擋 lint）。之後加 chi middleware stack 時跳過這個；真的需要 real IP 時，評估安全的替代方案（例如只在已知 trusted proxy 後面才啟用，或用明確的 proxy 白名單機制）。

**CORS preflight 要帶 `Access-Control-Request-Method` header 才會通**（M3b）
標準 CORS preflight 必須帶 `Access-Control-Request-Method` header，`go-chi/cors` 才會回 200 + `Access-Control-Allow-Origin`。手動 curl 測試 OPTIONS 時別忘了加這個 header，否則會誤判 CORS 設定有問題。若想讓不帶此 header 的 OPTIONS 也回 200，需額外加 `r.MethodNotAllowed(...)` handler（見 `apps/ff14-marketwatch/cmd/api/main.go`）。

**`chiMiddleware.Timeout` 巢狀只能縮短、不能延長 deadline**（M5b.0）
`go-chi/chi/v5` 的 `middleware.Timeout(d)` 是用 `context.WithTimeout(r.Context(), d)` 包 request ctx。當全局 `r.Use(Timeout(60s))` 與 sub-router 的 `r.Use(Timeout(5m))` 巢狀時，內層 child context 的 deadline 取「parent 與自己之中較早者」（`context.WithTimeout` 語意），所以**外層 60s 永遠先到、sub-router 的 5min 完全無效**。M5b.0 的 per-world scrape ~289s 因此被全局 60s cancel、回 `context deadline exceeded`。解法：移除全局 `Timeout` middleware，改用 per-handler `context.WithTimeout`（各 route 自訂 10s~5min，見 `internal/handler/*.go` 與 admin sub-router）；或只在需要短逾時的 route group 套 `Timeout`，**不要套全局**。教訓一句話：middleware 的 timeout 是「上限收斂」不是「就近覆蓋」，inner 永遠無法放寬 outer 設的 deadline。

**`defer` 內的 DB cleanup 必須用 `context.Background()` 而非 request ctx**（M3c）
HTTP handler 內 `defer` 觸發時，request ctx 可能已經 cancel（client 斷線 / request timeout / handler return 後某些 framework 自動 cancel）。defer 若用該 ctx 做 DB cleanup 會 silent fail（返回 `context canceled` 錯誤、若被 `_ =` 吞掉就完全無痕跡）。M3c 的 `FinishScrapeJob` 踩到，造成 dangling `status="running"` row。
正確 pattern：
```go
defer func() {
    finCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    _ = q.FinishScrapeJob(finCtx, ...)
}()
```
適用範圍：任何 defer 內的「最終一致性」操作（DB cleanup、檔案 flush、external API 通知等），凡是需要「即使 parent ctx 死了也要跑完」的清理動作。

**`sql.Null*` 不能直接 JSON marshal、handler 需 DTO、test decode 也要對稱**（M3c）
sqlc 生成的 model 用 `sql.NullInt32` / `sql.NullString` / `sql.NullTime` 表 nullable 欄位。直接 `json.Marshal(dbRow)` 會輸出 `{"Int32":42,"Valid":true}` 醜結構、不利於 client。
解法 1（handler 輸出）：定義 DTO，nullable 用 pointer 表 JSON null：
```go
type scrapeJobDTO struct {
    ID         int64   `json:"id"`
    ItemsCount *int32  `json:"items_count"`
    FinishedAt *string `json:"finished_at"`
}
func toDTO(j db.ScrapeJob) scrapeJobDTO { ... }
```
解法 2（integration test 反序列化要對稱，M3c PR #17 CI catch 到）：response 既然是 `*int32`，test `json.Decode` 不能用 `sql.NullInt32` 接（會炸 "cannot unmarshal number into Go struct field of type sql.NullInt32"）。在 test 內定義 inline anonymous struct 對應 DTO，避免從 handler package export 內部 type。

**templ generated `*_templ.go` 要 commit、不要 gitignore**（M5a）
`templ generate` 從 `.templ` 編出對應 `*_templ.go`，跟 sqlc generated code 同性質：**generated 但必須進 git**。理由：Docker / CI build 不跑 `templ generate`（不裝 templ CLI），直接 `go build` 讀 committed 的 `*_templ.go`；沒 commit 就 build 失敗找不到 `web.Dashboard` 之類的函式。工作流：改 `.templ` → `make templ-gen`（或 `templ generate`）→ `.templ` 與 `*_templ.go` **兩個都 `git add`**。**不要**把 `*_templ.go` 加進 `.gitignore`。同理 `internal/web/static/tailwind.css`（Tailwind 編譯產出）也要 commit。

**Tailwind 用 standalone CLI binary、不要引入 npm / Node**（M5a）
前端樣式用 Tailwind 的 standalone executable（`tailwindcss-windows-x64.exe`），不裝 npm、不加 `package.json`，維持「single Go binary、無 Node 依賴」的部署模型。`bin/tailwindcss.exe` 放本機、`bin/` 進 `.gitignore`（binary 太大不 commit）；**編譯產出的 `tailwind.css` 要 commit**（讓 Docker build 不需要 Tailwind binary）。standalone CLI 最新版已是 **Tailwind v4**，採 CSS-first config（`@import "tailwindcss"` 風格），與舊教學的 `tailwind.config.js` + `@tailwind base/components/utilities` 三段式不同；跟著 binary 版本走、別硬套 v3 寫法。改 style 後 `make tailwind-build` 重新產出再 commit。

**新增 `.templ` 後若用了新 Tailwind class，必須重跑 `make tailwind-build` 並 commit `tailwind.css`**（M5b）
Tailwind standalone 用 content scan 決定要輸出哪些 class；初次 build 只掃當時存在的 `.templ`，之後新增的 template 用到的新 class 不會自動進 CSS。M5b 新增 `admin.templ` 用了 `bg-purple-600`、`bg-green-600`、`bg-blue-600`，沒重建 CSS 導致按鈕無色（只能反白才看到文字）。觸發時機：**每次新增或改 `.templ` 並用到以前沒出現過的 Tailwind class 時**，一律重跑 `./bin/tailwindcss.exe -i ... -o ... --minify` 並 `git add tailwind.css`。

**`go:embed` 在 compile time 嵌入、build cache 可能帶舊版靜態檔**（M5b）
`//go:embed static/*` 是 compile-time 嵌入，binary 帶的是 build 當下的檔案版本。更新 `tailwind.css` 後若只重啟舊 binary（或 `go build` 從 cache 讀），server 仍回舊版 CSS。確認方法：`curl http://localhost:8081/static/tailwind.css | wc -c` 看 size 是否與磁碟一致。若不一致，用 `go build -a`（強制略過 cache）重建，或確認 `go build` 的 working directory 正確。Windows 下特別注意：Bash tool 的 `cd` 不跨 command 保留，應改用 PowerShell（`Set-Location` 後同一 session 執行 `go build`）。

**`hx-headers` 在 templ 裡需用 HTML entity escape 引號**（M5b）
htmx 的 `hx-headers='js:{"Authorization":"Bearer "+...}'` 在 `.templ` 檔中若直接寫雙引號，templ 會當 attribute value 結束而截斷。解法：將內層引號改成 HTML entity `&quot;`：
```html
hx-headers="js:{&quot;Authorization&quot;:&quot;Bearer &quot;+(localStorage.getItem(&quot;adminToken&quot;)||&quot;&quot;)}"
```
這讓 htmx 在 client 端正確 eval JS expression 並帶入 Bearer token。

**第四個 ISP 應用：web handler 的 `itemDetailService` / `jobLister`**（M5b）
延續 M3a/M3c/M5a 的 interface 隔離模式（sqlc→service→admin handler→web handler），M5b 在 `internal/web/handlers.go` 新增兩個小 interface：
```go
type itemDetailService interface {
    Get(ctx context.Context, id int64, world string) (*service.ItemDetail, error)
    History(ctx context.Context, id int64, world string, days int32) (*service.ItemHistory, error)
}
type jobLister interface {
    ListJobs(ctx context.Context, limit int32) ([]db.ScrapeJob, error)
}
```
`*service.ItemService` 與 `*service.ScraperService` 自然滿足、smoke test 注入 fake 不起 DB。**規則定型（第 4 次確認）**：每新增一層都在「呼叫端」package 內宣告自己用到的最小 interface，不共用大 interface、不從被呼叫端 export。

**Server-side SVG chart：`buildPriceChart` 純函式 + `ChartView` struct**（M5b）
`internal/web/chart.go` 的 `buildPriceChart([]db.MarketSnapshot) ChartView` 負責所有數學（座標映射、y 軸翻轉、index 等距 x、flat line 防除零），templ 只做字串插值進 `<polyline points={...}>`。邊界規則：過濾 null `min_price_nq` 後 < 2 點 → `HasData=false`，template 顯示「資料不足」而非破圖；所有值相同時 y 取 viewBox 中線。SVG chart 放在 `MarketPanel` 的 `HasData` 條件**外**（chart 用 history 資料，不依賴 latest_market，無論市場快照是否存在都應顯示走勢容器）。

---

## 里程碑狀態

| 階段 | 狀態 | 內容 |
|---|---|---|
| **M0** 環境 | ✅ 完成 | monorepo、go.work、docker-compose、urlshortener 搬遷、ff14 骨架 |
| **M1** Universalis client | ✅ 完成（PR #2） | `packages/httpclient`、`internal/universalis` client、繁中服 worlds discovery |
| **M2** Wiki scraper | ✅ 完成（PR #6） | `internal/wiki`：rendered HTML 解析（非 wikitext）、8 個職業子頁面、1962 物品。`packages/httpclient` 加 `DisableHTTP2` 繞 Cloudflare |
| **M3a** DB + Storage | ✅ 完成（PR #10） | 3 表 + view goose migration（embedded）、sqlc query、`internal/translation` 雙來源 CSV pipeline（並行 errgroup）、5 個 debug endpoints、5 個 integration tests |
| **M3b** HTTP + Service | ✅ 完成（PR #14） | chi router、service 層、查詢 API（`/items`、`/dashboard`、`/items/{id}/history`） |
| **M3c** Admin + Auth | ✅ 完成（PR #17） | bearer auth middleware、4 個 admin endpoints（scrape wiki/prices/translations + jobs）、移除 7 個 debug endpoints。defer 用 `context.Background()` 防 dangling job。**v1 backend 至此收口** |
| **M5a** 前端 Dashboard + Items | ✅ 完成（PR #21） | htmx + templ + Tailwind v4、Dashboard revenue 排行榜、Items 列表 + filter + cursor pagination |
| **M5b** 前端 Item 詳情 + Admin | ✅ 完成（PR #26） | `/items/{id}` world 選擇器 + server-side SVG chart、`/admin` token + scrape 按鈕 + jobs 表 |
| **M4** Scheduler | 待辦 | cron、pg_try_advisory_lock、scrape_jobs |
| **M6** 部署 | 待辦 | Dockerfile、fly.io、CI deploy |
| **M7** Portfolio 加分 | 待辦 | ADR、integration test、README 架構圖 |

---

## ff14-marketwatch 核心設計決策

### 資料來源

- **物品清單**：`https://ff14.huijiwiki.com/api.php?action=parse&page={page}&prop=text` — MediaWiki API 取 **rendered HTML**（非 wikitext），8 個職業子頁面分別 fetch。HTML 內 `<span data-name="ID" data-type="item">` 提供 itemID、`.item-name a` 提供中文名、表格第一欄 `<td>` 提供 level。詳見 `docs/M2_Discovery.md`
- **市場價格**：`GET https://universalis.app/api/v2/{worldDcRegion}/{itemIds}` — 一次最多 100 個 ID；v1 固定查繁中服 DC「陸行鳥」

### Wiki Cloudflare workaround（M2 已實作）

`ff14.huijiwiki.com` 在 Cloudflare 後面，對 Go 預設 client 會擋兩層：

1. **TLS fingerprinting**：Go `net/http` 預設帶 HTTP/2 ALPN（`h2`），TLS handshake 跟瀏覽器不同 → 403。解法：`httpclient.Config.DisableHTTP2 = true`，強制 HTTP/1.1。
2. **User-Agent 檢查**：自定義 bot-style UA 會收到 JS challenge。解法:`WIKI_USER_AGENT` 設成瀏覽器風格（Chrome/Firefox）。

**這是脆弱方案**。若 Cloudflare 升級偵測導致 wiki client 失效，fallback 優先序：

1. 改用 `Data:GCSupplyDuty.json`（`?action=raw` 不過 Cloudflare）+ XIVAPI 或其他來源補中文名
2. 用 headless browser（chromedp / rod）做真實 TLS handshake
3. 聯絡 灰機 wiki 維護者申請 API key 或 whitelist

詳細實作見 `apps/ff14-marketwatch/internal/wiki/client.go` 與 `packages/httpclient/client.go` 的 `DisableHTTP2`。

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

## 開發工作流程（PR-based，強制執行）

**所有改動都走 PR，不直接 push main。** 即使是文件、CLAUDE.md、CI 設定也一樣。

### 標準流程

```bash
# 1. 從最新的 main 開分支
git checkout main && git pull
git checkout -b <type>/<short-description>

# 2. 做改動、commit（小步多 commit 比一個巨大 commit 好）
git add <files>
git commit -m "<type>: <imperative summary>"

# 3. push 並開 PR
git push -u origin HEAD
gh pr create --fill --base main          # 或加 --title / --body 客製
```

### Branch 命名

| 前綴 | 用途 | 範例 |
|---|---|---|
| `feat/` | 新功能 | `feat/m1-universalis-client` |
| `fix/` | Bug 修正 | `fix/ratelimit-overflow` |
| `refactor/` | 重構 | `refactor/extract-config-package` |
| `test/` | 補測試 | `test/wiki-parser-fixtures` |
| `ci/` | CI / 工作流程 | `ci/add-staticcheck` |
| `chore/` | 雜項（依賴、文件、設定） | `chore/update-claude-md` |
| `docs/` | 純文件 | `docs/add-adr-monorepo-tool` |

### Commit message

Conventional Commits 格式：`<type>: <imperative present-tense summary>`。範例：
- `feat: add Universalis batch client with rate limiter`
- `test: cover 5xx retry backoff in universalis client`
- `chore: bump pgx to v5.10`

跨多檔案的大改動，第二行起寫詳細說明（限 72 字）。

### PR 規則

- PR title 同 commit 規範（`type: summary`）
- PR body 用 `.github/pull_request_template.md` 範本（gh CLI `--fill` 會自動帶）
- **合併條件**：CI (`Lint & Test`) 全綠 + 自我 review checklist 全勾
- 合併方式預設 **squash merge**，main 維持線性歷史
- 合併後本機刪 branch：`git checkout main && git pull && git branch -d <branch>`
- **PR 開完後，把 PR description 全文也貼進對話訊息**：使用者的 reviewer（在 Cowork sandbox 內）看不到 private GitHub PR description，需要在訊息裡直接看到 coverage 數字、deviation 說明、acceptance criteria 結果。執行模型完成 M-stage 的最終回報應包含：PR URL + PR description 全文 + 任何補充。

### 何時不該開 PR

只有兩種情況可以 commit 後**不開 PR**：
1. 使用者明確說「先 commit 在本機，PR 之後再開」
2. 工作還沒做完、想階段性 commit 留紀錄 — 此時不要 push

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

### 工具選用

驗證與探查命令請用 Go 或 shell（Git Bash），**不要呼叫 Python**。理由：
- production code 是 Go，用 Python 驗證等於繞過了真正要測的東西（CSV encoding 細節、UTF-8 BOM、空欄位處理 Go 跟 Python 行為不同）
- 開發機器沒裝 Python，呼叫會直接 fail
- 替代工具一覽：

| 想做的事 | 用這個 |
|---|---|
| 看 CSV 結構 | `head -3 file.csv`、`awk -F,`，或寫 fixture test |
| 美化 JSON | `jq`（已是 M1/M2/M3a brief 標配） |
| 發 HTTP | `curl` |
| 一次性資料探查 | 寫 `cmd/<name>/main.go` 一次性 Go script，跑完刪掉 |

### 請做

- 遵循 urlshortener 的既有 pattern（chi router、pgx、goose migration、sqlc、slog）
- ff14-marketwatch 新增 handler 時一律放 `internal/handler/`，業務邏輯放 `internal/service/`
- 每個新功能搭配對應單元測試；integration test 用 `testcontainers-go`（M2+）
- migration 檔案命名：`NNN_description.sql`，放 `internal/db/migrations/`
- sqlc query 放 `internal/db/query/`，跑 `sqlc generate` 產出 `internal/db/`
- PR 說明填 `.github/pull_request_template.md` 的格式

### 不要做

- **不要 `git push` 到 main**（永遠走 PR；main branch protection 也會擋）
- 不要改 urlshortener 的業務邏輯（除非當前 M-stage brief 明確要求）
- 不要實作 `packages/` 內的 stub（直到某個 M-stage 真的需要該 package）
- 不要動 `D:\ForCoding\GoProject\src\urlshortener\`（原始備份）
- 不要動 `D:\ForCoding\GoProject\src\PlayGround\`
- 不要矇混驗收條件 —— 過不了就標 ✗，不要打勾

### 遇到狀況

| 狀況 | 處理方式 |
|---|---|
| `go test` 失敗 | 先讀錯誤訊息與 stack trace；若是當前任務的程式碼問題就修；若是既有程式碼問題，回報使用者 |
| `make dev-up` 起不來 | 確認 Docker Desktop 已開；看 `docker compose logs` 找原因；網路 port 衝突可改 docker-compose.yml |
| DB migration 有衝突 | 不覆蓋既有 migration；新增更高版號的 migration 檔 |
| Universalis API 5xx | 指數退避；失敗的 item 標記下次優先重試 |
| PR CI 失敗 | 在同一 branch 上 fix 後再 push（會自動更新 PR）；不要關 PR 重開 |
| `gh` 沒裝或沒登入 | 提示使用者執行 `gh auth login`；先把 commit/push 做完，PR 由使用者手動開 |
| 任何驗收條件過不了 | 誠實標記 ✗ 並說明原因；不要為了打勾而 hack |
