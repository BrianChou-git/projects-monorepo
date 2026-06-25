# M5b Hand-off Brief: Item 詳情頁 + Admin 頁（htmx + templ）

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付一支 `feat/m5b-frontend-detail-admin` PR，CI 全綠、§5 驗收條件全部 ✓ + PR description 全文貼回對話。
> **前置依賴**：**M5b.0（`feat/m5b0-per-world-prices`）必須先 merge**。詳情頁的 world 選擇器要靠 M5b.0 寫進 DB 的 per-world snapshot 才有資料；M5b.0 沒進，選 world 會全部空白。

---

## 0. Claude Code 設定 + 先讀這些

**啟動前確認（CLAUDE.md / handoff §7.4）**：
- **Effort=medium、Model 顯式選 Sonnet（非 auto）** —— Effort=high 隱性升 1M context 炸 credit
- **Context > 70% 強制 `/compact`**（每 commit 後檢查）。Step 3 / Step 5 / Step 7 是天然 checkpoint
- 本 brief 控在 ~360 行（M3c 500+ 行教訓）

動工前讀：
1. `CLAUDE.md` —「Go 開發踩坑備忘」全段（特別 `go get` workspace 不更新 go.mod、`*_templ.go` 要 commit、ISP for testability）
2. `docs/M5a_Handoff_Brief.md` — 結構範本與 templ/htmx/tailwind 工具鏈（**本 brief 不重複工具鏈**，沿用 M5a 已建好的）
3. `apps/ff14-marketwatch/internal/web/{layout,dashboard,items}.templ` + `handlers.go` — 既有 templ 風格、`WebHandler` 結構、view-model 轉換 pattern（在 handler 層做、不污染 service）
4. `apps/ff14-marketwatch/internal/service/items.go` — `Get(ctx,id,world) → *ItemDetail`、`History(ctx,id,world,days) → *ItemHistory`（M5b 直接呼叫，**不要改 service**）
5. `apps/ff14-marketwatch/internal/universalis/world.go` — `DataCenterChocobo`（"陸行鳥"）+ `ChocoboWorlds`（8 個，world 下拉 single source of truth）
6. `apps/ff14-marketwatch/internal/db/models.go` — `LatestMarket` / `MarketSnapshot` 欄位（皆 `sql.Null*`，render 前要轉）
7. `apps/ff14-marketwatch/cmd/api/main.go` 第 ~116-149 行 — HTML routes 與 `/api/v1/admin/*` 路由（admin 頁要 POST 的對象）

---

## 1. 目標

讓 `ff14-marketwatch` 補齊剩下 2 個 HTML 頁面：

1. **`/items/{id}`** — Item 詳情頁：三語名（TC/CN/EN）+ level + 職業 + category + **world 選擇器**（DC 聚合 + 8 worlds）+ 當前 latest market 數值 + **過去 7 天 server-side SVG 價格走勢圖**
2. **`/admin`** — Admin 頁：localStorage 存 token + 3 個 scrape 按鈕 + 結果顯示 + recent jobs 表

延續 M5a 的 htmx + templ + Tailwind，全部編譯進同一 Go binary。

**已拍板決策（不要重議）**：
- Chart = **(A) 純 server-side SVG**（無 JS chart library、無 CDN）
- History 視窗 = **7 天固定**，v1 不開放使用者切換
- World 維度 = **DC「陸行鳥」聚合（預設）+ 8 個 ChocoboWorlds 可選**
- Admin token = **localStorage**
- Scrape UX = **(A) 按鈕 disable + loading text**（不做 polling / websocket）

---

## 2. 範圍

### 2.1 In scope

| 路徑 | 內容 |
|---|---|
| `internal/web/item_detail.templ` | 新增：詳情頁（完整 layout）+ world `<select>` + market panel + SVG chart |
| `internal/web/admin.templ` | 新增：admin 頁（完整 layout）+ token 區 + 3 按鈕 + result pane + jobs 容器 |
| `internal/web/chart.go` | 新增：`buildPriceChart([]db.MarketSnapshot) ChartView` server-side 算 SVG 座標 |
| `internal/web/handlers.go` | 加 `ItemDetailHTML`、`ItemMarketHTML`(partial)、`AdminHTML`、`AdminJobsTableHTML`(partial)；加對應 view-model 轉換 |
| `internal/web/layout.templ` | nav 加「Admin」連結（現有只有 Dashboard / Items）|
| `cmd/api/main.go` | 註冊 `/items/{id}`、`/items/{id}/market`、`/admin`、`/admin/jobs-table`；`NewWebHandler` 簽章加 item 詳情 + jobs 依賴 |
| `internal/web/handlers_test.go` | 加 smoke tests（§3.6）|

**templ 工作流**：寫完 `.templ` → `make templ-gen`（或 `templ generate`）→ 產出 `*_templ.go`，**兩個都 commit**（M5a 已建 target）。

### 2.2 Out of scope（不要做）

- ❌ 動 backend `/api/v1/*` JSON API contract（既有不動）
- ❌ 動 `internal/service/*`（`Get`/`History`/`ListJobs` 已存在，直接呼叫）
- ❌ Server-side admin auth 重做（admin 頁 token 走既有 `/api/v1/admin/*` bearer middleware）
- ❌ user 帳號 / login form（v1 無 user 概念）
- ❌ JS chart library / CDN（決策 A：純 SVG）
- ❌ npm / Node / JS framework
- ❌ History 天數切換 UI（v1 固定 7 天）
- ❌ 動 urlshortener、直接 push main、自己 merge

---

## 3. 設計細節

### 3.1 詳情頁 `/items/{id}`

Handler `ItemDetailHTML`：
```go
func (h *WebHandler) ItemDetailHTML(w http.ResponseWriter, r *http.Request) {
    id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
    if err != nil { http.Error(w, "invalid id", http.StatusBadRequest); return }

    world := r.URL.Query().Get("world")
    if world == "" { world = universalis.DataCenterChocobo } // 預設 DC 聚合

    ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
    defer cancel()

    detail, err := h.itemDetail.Get(ctx, id, world)
    if errors.Is(err, apperrors.ErrNotFound) { http.NotFound(w, r); return }
    if err != nil { /* 500 */ }

    hist, err := h.itemDetail.History(ctx, id, world, 7) // 固定 7 天
    if err != nil { /* 500 */ }

    view := toItemDetailView(detail, world)          // 含三語名/level/job/category + market
    chart := buildPriceChart(hist.Snapshots)         // §3.3
    worlds := append([]string{universalis.DataCenterChocobo}, universalis.ChocoboWorlds...)
    _ = ItemDetail(view, chart, worlds, world).Render(r.Context(), w)
}
```

**World 切換**：`<select>` 用 htmx 局部換 market panel + chart（與 M5a items filter 同模式）：
```html
<select name="world" hx-get={ fmt.Sprintf("/items/%d/market", view.ID) }
        hx-target="#market-panel" hx-swap="outerHTML">
    for _, wd := range worlds {
        <option value={ wd } selected?={ wd == selectedWorld }>
            if wd == "陸行鳥" { 陸行鳥（DC 聚合） } else { { wd } }
        </option>
    }
</select>
```
`ItemMarketHTML`（partial handler，GET `/items/{id}/market?world=`）回 `#market-panel` fragment（market 數值 + SVG chart，**無 layout**），邏輯同上但只 render partial。
> 備案（若 htmx 局部換嫌麻煩）：`<select>` 改普通 `<form method="get">` 整頁 reload `?world=`，可接受、但 partial 較順手。

**Item 基本資料區**：`name_tc`（缺則 fallback `name_cn`）、`name_cn`、`name_en`、level、`wiki.JobNameTC(job)`（**不要 hardcode 職業名**）、category。

### 3.2 Market panel（nullable 處理）

`db.LatestMarket` 全是 `sql.Null*`，render 前轉成 view-friendly：
```go
type MarketView struct {
    HasData         bool
    World           string
    MinPriceNQ      string // "—" if null
    MinPriceHQ      string
    CurrentAvgPrice string
    SaleVelocity    string
    UnitsForSale    string
    LastUpload      string // 格式化時間
    FetchedAt       string
    Stale           bool   // now - FetchedAt > 2h（沿用 plan §7 stale 定義）
}
```
`detail.LatestMarket == nil`（該 world 無資料）→ `HasData=false`，顯示「此 world 尚無市場資料」提示（常見於剛 merge M5b.0 還沒 re-scrape，或冷門 world）。

### 3.3 Server-side SVG 走勢圖（`chart.go`）

**輸入**：`[]db.MarketSnapshot`（7 天內、`fetched_at` 升冪；service 已排序則直接用，否則自行排序）。
**主線**：`min_price_nq` 對 `fetched_at`。HQ 若多數非 null 可加第二條淡色線（可選）。

```go
type ChartPoint struct{ X, Y float64 }
type ChartView struct {
    HasData  bool      // len>=2 才畫線
    Polyline string    // "x1,y1 x2,y2 ..." for <polyline points=...>
    YMaxLbl  string    // y 軸頂端價格標籤
    YMinLbl  string
    XStart   string    // 最早日期
    XEnd     string    // 最晚日期
    ViewBoxW int       // e.g. 600
    ViewBoxH int       // e.g. 200
}
```
演算法：固定 viewBox（如 600×200、留 padding 40）；x 依「index 等距」或「時間比例」皆可（v1 點數少，**index 等距較穩**）；y 依 `[minPrice, maxPrice]` 線性映射（注意 SVG y 軸向下要翻轉）。

**邊界**：
- 0 或 1 點 → `HasData=false`，templ 顯示「資料不足，無法繪製走勢」（M4 排程上線前、history 多半只有手動 scrape 的 1~2 筆，這是常態，不是 bug）
- 所有值相同 → 畫水平線（min==max 時 y 全取中線，避免除以 0）
- `min_price_nq` 為 null 的點 → 跳過或視為斷點（簡單起見：過濾掉 null 點再算）

templ 端純粹把 `ChartView` 的字串塞進 `<svg viewBox=...><polyline points={ chart.Polyline } .../></svg>`，**templ 不做數學**。

### 3.4 Admin 頁 `/admin`

`AdminHTML`：回傳靜態 shell（無需 server 端資料）。三段：

**(1) Token 區**（localStorage）：
```html
<input id="admin-token" type="password" placeholder="Admin Token"/>
<button onclick="localStorage.setItem('adminToken', document.getElementById('admin-token').value)">儲存 Token</button>
<script>
  document.getElementById('admin-token').value = localStorage.getItem('adminToken') || '';
</script>
```

**(2) 3 個 scrape 按鈕** → htmx POST 既有 authenticated 端點，token 從 localStorage 帶進 header：
```html
<button hx-post="/api/v1/admin/scrape/wiki"
        hx-headers='js:{"Authorization":"Bearer "+(localStorage.getItem("adminToken")||"")}'
        hx-target="#result" hx-swap="innerHTML"
        hx-disabled-elt="this" hx-indicator="#spin">
    Scrape Wiki
</button>
<!-- 另兩個：/api/v1/admin/scrape/prices、/api/v1/admin/sync/translations -->
<span id="spin" class="htmx-indicator">執行中…（最長 ~2 分鐘）</span>
<pre id="result" class="bg-gray-100 p-3 text-xs overflow-auto"></pre>
```
> 端點實際路徑（已確認 main.go）：`/scrape/wiki`、`/scrape/prices`、**`/sync/translations`**（注意不是 `/scrape/translations`）、`/jobs`。
> 結果顯示走「決策 A 最簡」：response JSON 直接 swap 進 `<pre>`。`hx-disabled-elt="this"` 達成按鈕 disable，`hx-indicator` 達成 loading text。
> 401（token 錯／空）也會 swap 進 `<pre>`，使用者看得到錯誤訊息即可。

**(3) Recent jobs 表**：頁面載入 htmx GET web 端 partial `/admin/jobs-table`：
```html
<div hx-get="/admin/jobs-table" hx-trigger="load, every 30s" hx-swap="innerHTML">載入中…</div>
```
`AdminJobsTableHTML`（web handler，**in-process 呼叫 `scraperSvc.ListJobs`**，read-only）回 HTML 表格 partial。
> **設計取捨**：jobs 列表是非敏感的作業 metadata（job_type/status/時間/筆數），本 brief 讓它走**未授權的 web partial**（與 M5a「HTML route 直接呼叫 service」一致），避免在前端塞 token 進 GET。若你要求 jobs 也需 token，改成 htmx GET 既有 `/api/v1/admin/jobs` + header、再用 JS render——但那較複雜，**預設用 web partial**。

### 3.5 WebHandler 依賴（ISP，延續 M3a/M3c/M5a pattern）

`WebHandler` 目前有 `items` / `dashboard`。M5b 新增兩個小 interface（只宣告用到的方法）：
```go
type itemDetailService interface {
    Get(ctx context.Context, id int64, world string) (*service.ItemDetail, error)
    History(ctx context.Context, id int64, world string, days int32) (*service.ItemHistory, error)
}
type jobLister interface {
    ListJobs(ctx context.Context, limit int32) ([]db.ScrapeJob, error)
}
```
`NewWebHandler` 加參數（傳 `*service.ItemService` 與 `*service.ScraperService`，自然滿足 interface）；`main.go` 對應更新。**新增到 CLAUDE.md ISP 案例清單的第 4 個應用**（見 §8 回填）。

### 3.6 Smoke tests（`handlers_test.go`）

用 fake 實作上述 interface（不起真實 DB），加 4 個：
1. `GET /items/123`（fake Get 回有效 detail + History 回 3 筆）→ 200 + body 含物品名 + 含 `<svg`
2. `GET /items/999`（fake Get 回 `apperrors.ErrNotFound`）→ 404
3. `GET /admin` → 200 + body 含「Admin」與 token input
4. `GET /admin/jobs-table`（fake ListJobs 回 2 筆）→ 200 + **不含** `<html>`（確認 partial）

Coverage 目標：`internal/web` 維持 ≥ 60%。

---

## 4. 執行步驟

### Step 1 — branch（從已 merge M5b.0 的 main 開）
```bash
git checkout main && git pull        # 確認 M5b.0 已在 main
git checkout -b feat/m5b-frontend-detail-admin
```

### Step 2 — chart.go + item_detail.templ
寫 `chart.go`（純函式、可單測）+ `item_detail.templ`。`make templ-gen` → `cd apps/ff14-marketwatch && go build ./...`。
commit：`feat(web): add item detail page with server-side SVG price chart`

### Step 3 — detail handlers + route 註冊
`handlers.go` 加 `ItemDetailHTML` + `ItemMarketHTML`；`main.go` 註冊 `/items/{id}`、`/items/{id}/market`；`NewWebHandler` 簽章更新。
驗證：
```bash
make dev-up && sleep 5
curl -s "http://localhost:8081/items/<某個存在的id>" | grep -E 'svg|物品'
curl -s "http://localhost:8081/items/<id>/market?world=伊弗利特" | head
```
commit：`feat(web): wire item detail and market partial routes`
⚠️ Context checkpoint：commit 後檢查，>70% 就 `/compact`。

### Step 4 — admin.templ + admin handlers
`admin.templ` + `AdminHTML` + `AdminJobsTableHTML`；nav 加 Admin 連結；`main.go` 註冊 `/admin`、`/admin/jobs-table`。
commit：`feat(web): add admin page with scrape buttons and jobs table`

### Step 5 — 瀏覽器手動驗證
```bash
make dev-up
```
瀏覽器：
- `/items/{id}`：看到三語名 + market 數值 + SVG 線圖；切 world `<select>` → market panel 局部刷新（DevTools Network 看到 `/items/{id}/market?world=`）
- `/admin`：輸入 token → 存 → 按 Scrape Prices → 按鈕 disable + loading → 結果 JSON 顯示；jobs 表自動載入
commit（若有微調）：`fix(web): ...`

### Step 6 — smoke tests
```bash
cd apps/ff14-marketwatch && go test -cover ./internal/web/...   # ≥60%
```
commit：`test(web): smoke tests for item detail and admin handlers`

### Step 7 — build/lint + push + PR
```bash
cd apps/ff14-marketwatch && go mod tidy
make build && make test && make lint
git push -u origin HEAD
gh pr create --fill --base main --title "feat: M5b item detail and admin pages"
```
PR description 含 §5 全勾 + **詳情頁與 admin 頁各 1 張截圖** + 回填 CLAUDE.md 建議。**不要自己 merge。**

---

## 5. Acceptance Criteria

### 5.1 結構
- [ ] `internal/web/{item_detail,admin}.templ` + 對應 `*_templ.go` 已 commit
- [ ] `internal/web/chart.go` 存在；`buildPriceChart` 有 unit test 覆蓋邊界（0/1 點、flat、null）
- [ ] nav 含 Dashboard / Items / **Admin** 三連結

### 5.2 編譯測試
- [ ] `make build` / `make test` / `make lint` 全綠
- [ ] `cd apps/ff14-marketwatch && go mod tidy` 後 go.sum 無遺漏
- [ ] `internal/web` coverage ≥ 60%

### 5.3 HTTP 驗證
- [ ] `GET /items/{存在id}` → 200 HTML，含三語名 + `<svg`
- [ ] `GET /items/{不存在id}` → 404
- [ ] `GET /items/{id}/market?world=伊弗利特` → 200 partial（**不含** `<html>`）
- [ ] `GET /admin` → 200，含 token input + 3 按鈕
- [ ] `GET /admin/jobs-table` → 200 partial（不含 `<html>`）
- [ ] `GET /` `/items` 與 `/api/v1/*` 仍正常（M5a + backend 未受影響）

### 5.4 瀏覽器手動
- [ ] 詳情頁切 world `<select>` → market panel + chart 局部刷新（DC 聚合與某 world 數值不同，證明 M5b.0 per-world 生效）
- [ ] 7 天 SVG 線圖正確顯示；資料 <2 點時顯示「資料不足」而非破圖
- [ ] admin 頁存 token → 按 Scrape → 按鈕 disable + loading text → 結果顯示；jobs 表載入
- [ ] 兩張截圖附 PR

### 5.5 文件 / PR
- [ ] PR description 含 §5 結果 + 2 張截圖 + 回填 CLAUDE.md 建議
- [ ] PR description 全文貼回對話

---

## 6. 風險與升級時機

| 訊號 | 處理 |
|---|---|
| 切 world 後 market 全空 | 確認 **M5b.0 已 merge 且已 re-scrape**（per-world snapshot 存在）；冷門 world 無掛單屬正常 |
| SVG 線圖破版 / 座標爆掉 | 先用 `chart.go` unit test 固定 fixture 驗座標；檢查 y 軸翻轉與 min==max 除零 |
| htmx 局部換沒觸發 | DevTools Network 看 `/items/{id}/market` 是否發出；`hx-target` 是否對到 `#market-panel` |
| admin POST 回 401 | localStorage token 是否存對（=`ADMIN_TOKEN`，dev 預設 `dev-admin-token`）；header 是否帶上 |
| `templ generate` Windows 問題 | M5a 已驗證可用；確認 PATH，用 absolute path 呼叫 |
| Docker build 失敗 | CLAUDE.md 踩坑第 2 項：`go mod tidy` 後再 push |
| Context > 70% | commit → `/compact` → 繼續（Step 3/5/7 checkpoint）|
| 工時超過 8h | 暫停回報 |

---

## 7. 不要做（重申）
- ❌ 動 backend API / service / urlshortener
- ❌ JS chart library、npm、Node、JS framework
- ❌ History 天數切換 UI（固定 7 天）
- ❌ 直接 push main / 自己 merge

---

## 8. 完成後請回報
1. PR URL
2. **PR description 全文**（CLAUDE.md SOP）
3. §5 acceptance 結果 + 2 張截圖
4. 任何偏離 brief 的決策
5. **建議回填 CLAUDE.md**（特別：SVG server-side chart helper pattern、htmx `hx-headers` js: 帶 token、`hx-disabled-elt`/`hx-indicator` loading、`itemDetailService`/`jobLister` 作為第 4 個 ISP 案例）
6. M6（部署）優先級確認
