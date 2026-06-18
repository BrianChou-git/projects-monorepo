# M5a Hand-off Brief: 前端設置 + Dashboard + Items 列表（htmx + templ）

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付一支 `feat/m5a-frontend-setup` PR，CI 全綠、§5 驗收條件全部 ✓ + PR description 全文貼回對話。

---

## 0. 先讀這些再開始

你是新 session（`/clear` 過）。動工前**至少**讀完：

1. `CLAUDE.md` — 執行環境、PR workflow、**「Go 開發踩坑備忘」**全段（特別 `go:embed` 限制、defer ctx、go mod tidy）
2. `docs/FF14_MarketWatch_Plan.md` §9（前端方案選擇）— 整體規劃；本 brief 採「Go templates + htmx」方案（plan 列的選項 C，現以 templ 取代純 html/template）
3. `docs/Journal.md` —**最後一節「改進方向」**特別重要，本 brief 已套用：拆小、scope 收緊、context checkpoint 強化
4. `apps/ff14-marketwatch/cmd/api/main.go` — 既有 chi router 與 middleware stack，HTML routes 要加在這裡
5. `apps/ff14-marketwatch/internal/handler/items.go` 與 `dashboard.go` — 既有 JSON API handlers，HTML handlers 邏輯類似但 render templ
6. `apps/ff14-marketwatch/internal/service/items.go` 與 `dashboard.go` — HTML handlers 直接呼叫這些 service 函式（in-process，不走 HTTP）

---

## 1. 目標

讓 `ff14-marketwatch` 對外有 **2 個可瀏覽的 HTML 頁面**：

1. `/` — Dashboard 首頁（revenue 排行榜，跟 `GET /api/v1/dashboard` 同資料源）
2. `/items` — Items 列表（含 job filter + cursor pagination，htmx 觸發局部更新）

技術選型：**htmx + templ + Tailwind CSS**，全部編譯進現有的 Go binary（不額外開 web service）。M5b 接 item 詳情頁 + admin 頁。

---

## 2. 範圍

### 2.1 In scope

| 路徑 | 內容 |
|---|---|
| `apps/ff14-marketwatch/internal/web/` | 新建 package，含 templ 檔（.templ）、handlers（用 templ generate 出來的 .go） |
| `apps/ff14-marketwatch/internal/web/layout.templ` | base layout：header（nav with 「Dashboard」「Items」連結）、main content slot、Tailwind CSS link |
| `apps/ff14-marketwatch/internal/web/dashboard.templ` | dashboard 頁面 + revenue table component |
| `apps/ff14-marketwatch/internal/web/items.templ` | items 列表頁面 + items table（htmx target，可被部分換掉） |
| `apps/ff14-marketwatch/internal/web/handlers.go` | `DashboardHTML`、`ItemsHTML`、`ItemsTableHTML`（htmx partial） |
| `apps/ff14-marketwatch/internal/web/embed.go` | `go:embed` 靜態檔（htmx.min.js + tailwind.css） |
| `apps/ff14-marketwatch/internal/web/static/htmx.min.js` | 從 [htmx.org](https://htmx.org) 下載 v2.x 最新版（self-host，不靠 CDN） |
| `apps/ff14-marketwatch/internal/web/static/tailwind.css` | Tailwind 編譯產出（見 §3.3） |
| `apps/ff14-marketwatch/web-src/input.css` | Tailwind 編譯來源（含 `@tailwind base/components/utilities`） |
| `apps/ff14-marketwatch/tailwind.config.js` | Tailwind 設定（content 指向 .templ 檔） |
| `apps/ff14-marketwatch/Makefile`（或 root Makefile） | 加 `templ-gen` 與 `tailwind-build` targets |
| `apps/ff14-marketwatch/cmd/api/main.go` | 註冊 HTML routes（`/`、`/items`、`/items/table`）+ static file handler |
| `apps/ff14-marketwatch/go.mod` | 加 `github.com/a-h/templ` |

### 2.2 Out of scope（不要做）

- ❌ Item 詳情頁 + history chart（M5b）
- ❌ Admin 頁（M5b）
- ❌ User authentication（沒有 user 概念，admin 才需要 token）
- ❌ Dark mode / theming
- ❌ i18n（v1 就繁中為主）
- ❌ JS framework（沒有 React / Vue 之類）
- ❌ npm / Node 任何依賴（Tailwind 用 standalone CLI binary）
- ❌ 動 urlshortener
- ❌ 動 backend API（既有 JSON API 不動，新增的是 HTML 頁面）

---

## 3. 設計細節

### 3.1 templ 工具鏈

[templ](https://templ.guide/) 是 Go-native 的 type-safe HTML template。寫 `.templ` 檔，跑 `templ generate` 編出對應 `.go` 檔。`.go` 檔要 commit（跟 sqlc 一樣 pattern）。

安裝（執行模型自己跑、不需手動）：
```bash
go install github.com/a-h/templ/cmd/templ@latest
```

語法範例（這是 `.templ` 檔內容，不是 Go）：
```go
package web

templ Dashboard(items []DashboardRow) {
    @Layout("Dashboard") {
        <h1 class="text-2xl font-bold">今日 Revenue 排行榜</h1>
        <table class="min-w-full">
            for _, item := range items {
                <tr>
                    <td>{ item.NameTC }</td>
                    <td>{ fmt.Sprintf("%.0f", item.RevenueMax) }</td>
                </tr>
            }
        </table>
    }
}
```

跑 `templ generate` 後產出 `dashboard_templ.go`（autogen，**不要手改**，要 commit）。

### 3.2 htmx 互動模式

頁面初始渲染走 server-side templ。Items 列表的 filter / pagination 用 htmx 局部更新（不刷整頁）：

```html
<!-- items.templ -->
<form hx-get="/items/table" hx-target="#items-table" hx-trigger="change">
    <select name="job">
        <option value="">全部職業</option>
        <option value="CRP">刻木匠</option>
        <!-- ... -->
    </select>
    <input name="minLevel" type="number" />
</form>

<div id="items-table">
    @ItemsTable(initialItems, nextCursor)
</div>
```

`/items/table` 端點只回 partial（沒 layout 的 table fragment），htmx swap 進 `#items-table` div。Cursor pagination 的「下一頁」按鈕也走 htmx：
```html
<button hx-get={"/items/table?cursor=" + nextCursor} hx-target="#items-table" hx-swap="outerHTML">
    下一頁
</button>
```

### 3.3 Tailwind standalone CLI（不用 npm）

從 [tailwindcss/releases](https://github.com/tailwindlabs/tailwindcss/releases) 抓對應 OS 的 standalone binary（Windows: `tailwindcss-windows-x64.exe`）。**不要 commit binary** 進 repo（太大），執行模型在 Makefile target 用 `go:generate` 或 shell 指令下載到 `bin/tailwindcss`（gitignored）。

`tailwind.config.js`（CommonJS 格式，Tailwind 接受）：
```js
module.exports = {
  content: ["./internal/web/**/*.templ"],
  theme: { extend: {} },
  plugins: [],
}
```

`web-src/input.css`：
```css
@tailwind base;
@tailwind components;
@tailwind utilities;
```

`Makefile` target：
```makefile
tailwind-build:
	./bin/tailwindcss -i ./apps/ff14-marketwatch/web-src/input.css \
	                  -o ./apps/ff14-marketwatch/internal/web/static/tailwind.css --minify
```

產出的 `tailwind.css` **要 commit**（讓 Docker build 不需要 Tailwind binary）。

### 3.4 Static asset embed

`internal/web/embed.go`：
```go
package web

import "embed"

//go:embed static/*
var StaticFS embed.FS
```

`main.go` 註冊：
```go
import "io/fs"

staticFS, _ := fs.Sub(web.StaticFS, "static")
r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
```

Layout 內：
```html
<link rel="stylesheet" href="/static/tailwind.css">
<script src="/static/htmx.min.js"></script>
```

### 3.5 Handler 與 service 直接呼叫（不走 HTTP）

```go
// internal/web/handlers.go
type WebHandler struct {
    items     *service.ItemService
    dashboard *service.DashboardService
}

func (h *WebHandler) DashboardHTML(w http.ResponseWriter, r *http.Request) {
    rows, err := h.dashboard.Get(r.Context(), service.DashboardParams{
        World: "陸行鳥",
        Limit: 50,
    })
    if err != nil {
        http.Error(w, "internal error", 500)
        return
    }
    
    // 轉成 templ-friendly view model
    viewRows := toDashboardRows(rows)
    
    if err := web.Dashboard(viewRows).Render(r.Context(), w); err != nil {
        slog.Error("render dashboard", "err", err)
    }
}
```

Service return type 含 `db.Item` 之類，view model 轉換**在 handler 層**做（不污染 service）。

### 3.6 4 個 HTML route

| Path | Method | Handler | 說明 |
|---|---|---|---|
| `/` | GET | `DashboardHTML` | 首頁 = dashboard |
| `/items` | GET | `ItemsHTML` | items 列表頁（完整 layout） |
| `/items/table` | GET | `ItemsTableHTML` | items table fragment（htmx swap，無 layout） |
| `/static/*` | GET | file server | tailwind.css + htmx.min.js |

公開 API `/api/v1/*` 路由維持不變。

### 3.7 Filter + Pagination UX

Items 列表 query params 跟既有 `GET /api/v1/items` 對齊：
- `?job=CRP` filter
- `?minLevel=80&maxLevel=100`
- `?cursor=...` cursor pagination
- 預設 limit=50（M5a 先寫死，不開使用者調）

htmx 行為：
- `<select>` / `<input>` 上 `hx-trigger="change"` → 自動 fetch 新 table
- 「下一頁」button → fetch `/items/table?cursor=<next>`
- 沒 next_cursor 時不顯示「下一頁」（templ 條件渲染）

### 3.8 沒測試？

M5a 範圍**不要寫前端 E2E 測試**（會引入 Playwright / chromedp 等大依賴，超 scope）。靠：
- service 層既有 unit + integration tests（M3a / M3b 已有，仍綠就 OK）
- Handler 層的簡單 unit test（templ Render 不報錯、status code 200）

`internal/web/handlers_test.go` 寫 3 個 smoke test：
1. `GET /` 200 + body 含 "Dashboard"
2. `GET /items` 200 + body 含 "Items"
3. `GET /items/table?job=CRP` 200 + body 不含 `<html>`（確認是 partial 不是 full page）

Coverage 目標：`internal/web` ≥ 60%（這層 thin，主要邏輯在 service）。

---

## 4. 執行步驟

### Step 1 — branch + templ + Tailwind 工具鏈

```bash
git checkout main && git pull
git checkout -b feat/m5a-frontend-setup

# 裝 templ CLI（go install 在 user PATH 內）
go install github.com/a-h/templ/cmd/templ@latest
templ --version  # 確認可呼叫

# 下載 tailwindcss standalone binary（Windows）
mkdir -p bin
curl -L -o bin/tailwindcss.exe https://github.com/tailwindlabs/tailwindcss/releases/latest/download/tailwindcss-windows-x64.exe
./bin/tailwindcss.exe --help  # 確認可呼叫

# bin/ 加進 .gitignore
echo "bin/" >> .gitignore
```

commit：`chore(tooling): add templ and tailwindcss standalone to local dev`

### Step 2 — Embed 靜態 htmx + Tailwind input

下載 htmx：
```bash
mkdir -p apps/ff14-marketwatch/internal/web/static
curl -L -o apps/ff14-marketwatch/internal/web/static/htmx.min.js \
  https://unpkg.com/htmx.org@2.0.4/dist/htmx.min.js
```

建 `apps/ff14-marketwatch/web-src/input.css` 與 `apps/ff14-marketwatch/tailwind.config.js`（見 §3.3）。

跑首次 tailwind build：
```bash
./bin/tailwindcss.exe -i ./apps/ff14-marketwatch/web-src/input.css \
                     -o ./apps/ff14-marketwatch/internal/web/static/tailwind.css --minify
```

確認 `tailwind.css` 產出（即使只是 base reset 也應該有檔）。

commit：`feat(web): add htmx and tailwind static assets`

⚠️ Context checkpoint：到這邊（Steps 1-2）是 setup，下一步進入 templ 編寫 + 大量檔案，commit 後考慮 `/compact`。

### Step 3 — templ：layout + dashboard

寫 `apps/ff14-marketwatch/internal/web/layout.templ` + `dashboard.templ`，跑 `templ generate`（在 `apps/ff14-marketwatch/` 跑或 `internal/web/` 都行）。

確認生成的 `*_templ.go` 檔出現、可編譯：
```bash
cd apps/ff14-marketwatch && go build ./...
```

commit：`feat(web): add base layout and dashboard page templates`

### Step 4 — Handlers + main.go 註冊路由

寫 `handlers.go` + `embed.go`，main.go 加 4 個 HTML route + static file handler。**不要動既有 `/api/v1/*` 路由**。

驗證：
```bash
make dev-up
sleep 5
curl -s http://localhost:8081/ | head -50         # 看 HTML
curl -s http://localhost:8081/static/tailwind.css | head -5  # 看 CSS
# 瀏覽器開 http://localhost:8081/ 應該看到 dashboard
```

commit：`feat(web): wire HTML routes and static file server`

### Step 5 — items 頁 + htmx filter/pagination

寫 `items.templ` 含完整 layout 與 form。寫 `items_table.templ` 純 partial。Handler 端 `ItemsHTML` 與 `ItemsTableHTML` 都呼叫同一個 `service.ItemService.List`，差別只在 render 整頁還是 partial。

驗證 htmx 互動：瀏覽器開 `/items`、改變 filter `<select>`，看 table 是否局部刷新（network tab 應該看到 `/items/table?job=...` request）。Cursor 「下一頁」也測。

commit：`feat(web): add items list page with htmx filter and pagination`

### Step 6 — Smoke tests

3 個 handler test（§3.8 列表）。

```bash
cd apps/ff14-marketwatch && go test -cover ./internal/web/...
# 期望 coverage ≥ 60%
```

commit：`test(web): add smoke tests for dashboard and items handlers`

### Step 7 — Makefile + 文件

加 `templ-gen` 與 `tailwind-build` 兩個 Makefile target，讓未來改 templ / 改 style 後可以 `make templ-gen && make tailwind-build` 重建。

更新 `apps/ff14-marketwatch/.env.example`（不需要新 env var，但確認文件最新）。

**不需要動 plan / CLAUDE.md**（M5a 範圍內沒有打破任何既有 pattern）。

commit：`chore(build): add templ-gen and tailwind-build make targets`

### Step 8 — push + PR

```bash
make build && make test && make lint
git push -u origin HEAD
gh pr create --fill --base main --title "feat: M5a frontend setup with dashboard and items pages"
```

PR description 含 §5 全部勾選 + 建議回填 CLAUDE.md 的事項 + **附 2 張瀏覽器截圖**（dashboard 跟 items 列表）—— 截圖貼進 PR description 用 GitHub 拖拉上傳。

不要自己 merge。

---

## 5. Acceptance Criteria

### 5.1 工具鏈
- [ ] `templ --version` 可呼叫
- [ ] `./bin/tailwindcss.exe --help` 可呼叫（Windows）
- [ ] `bin/` 在 `.gitignore` 內

### 5.2 程式碼結構
- [ ] `internal/web/{layout,dashboard,items,items_table}.templ` 存在
- [ ] 對應的 `*_templ.go` 生成檔已 commit
- [ ] `internal/web/{handlers,embed}.go` 存在
- [ ] `internal/web/static/{htmx.min.js,tailwind.css}` 存在並 commit
- [ ] `web-src/input.css` + `tailwind.config.js` 存在

### 5.3 編譯與測試
- [ ] `make build` exit 0
- [ ] `make test` 全綠（既有 + 新 smoke tests）
- [ ] `make lint` 無錯
- [ ] coverage `internal/web` ≥ 60%

### 5.4 真實 HTTP 驗證
- [ ] `GET /` 回 HTML（包含 `<html>` + dashboard 標題）
- [ ] `GET /items` 回 HTML（含 filter form）
- [ ] `GET /items/table?job=CRP` 回 HTML partial（**不含** `<html>` tag）
- [ ] `GET /static/tailwind.css` 回 CSS（status 200、Content-Type 含 css）
- [ ] `GET /static/htmx.min.js` 回 JS（status 200）
- [ ] `GET /api/v1/items?limit=5` 仍正常運作（既有 API 不受影響）

### 5.5 瀏覽器手動驗證
- [ ] `make dev-up` 後瀏覽器開 `http://localhost:8081/` 顯示 dashboard，至少有部分物品列出（前提：DB 內已有 scrape data；若空，先 curl 一次 admin scrape）
- [ ] 點 nav 「Items」連到 `/items`，filter `<select>` 改變後 table 局部刷新
- [ ] 截圖兩張頁面附在 PR description

### 5.6 文件與 PR
- [ ] PR description 含 §5 結果 + 兩張截圖 + 建議回填 CLAUDE.md 事項
- [ ] PR description 全文貼回對話

---

## 6. 不要做（重申）

- ❌ Item 詳情頁 / history chart（M5b）
- ❌ Admin 頁（M5b）
- ❌ npm / Node 任何依賴
- ❌ JS framework
- ❌ 動 backend API 或既有 service
- ❌ 動 urlshortener
- ❌ 直接 push main / 自己 merge PR

---

## 7. 風險與升級時機

| 訊號 | 處理 |
|---|---|
| `templ generate` 在 Windows 出問題 | 確認 `go install` PATH、用 absolute path 呼叫；持續失敗回報 |
| Tailwind standalone binary 下載失敗（網路 / 防火牆） | 改用 `npm install -D tailwindcss` 並把 Node 依賴明示在 README（最後手段） |
| htmx 局部更新沒觸發 | 用瀏覽器 DevTools Network 看 request 是否發出、Response 是否是 partial。常見問題：`hx-target` 選錯 element |
| Docker build 失敗 | CLAUDE.md「Go 開發踩坑備忘」第 2 項：`cd apps/ff14-marketwatch && go mod tidy` 後再 push |
| Context 用量超過 70%（強制門檻不是建議） | **commit 當前進度 → `/compact` → 繼續**。**不要等到 90%**——M3c 教訓。Step 2 結束、Step 4 結束、Step 6 結束都是天然 checkpoint |
| 工時超過 10h（1.5x 預估上限） | 暫停回報 |

---

## 8. 完成後請回報

PR description + 對話最終訊息：

1. PR URL
2. **PR description 全文**（CLAUDE.md SOP）
3. §5 acceptance criteria 結果 + 兩張截圖
4. 任何偏離 brief 的決策
5. **建議回填 CLAUDE.md 的事項**（特別是 templ / htmx / tailwind 踩到的坑）
6. 建議的 M5b 優先級調整（若有）
