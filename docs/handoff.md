# Handoff — projects-monorepo / ff14-marketwatch

> **給新 session 的轉接文件**。舊 session context 用盡，這份濃縮目前狀態與下一步。
> 大量 reference 既有 `docs/Journal.md`、`CLAUDE.md`、`docs/FF14_MarketWatch_Plan.md`，**請務必先讀那三份**，本檔不重複它們的內容，只補空隙。

---

## 1. 專案總覽

Go monorepo（`github.com/BrianChou-git/projects-monorepo`）含兩個 app：既有的 **urlshortener**（已完成，不動）與正在開發的 **ff14-marketwatch**（FF14 籌備軍需品市場價格追蹤工具，繁中服陸行鳥 DC，資料源是灰機 wiki + Universalis API + 兩個 datamining CSV 翻譯）。v1 後端程式碼至 M3c 已全完成（17+ PR）、M5a 前端 setup + dashboard + items 列表也已交付（PR #21）。整體架構與技術棧見 `CLAUDE.md`「Monorepo 結構」、「技術棧」、「ff14-marketwatch 核心設計決策」三段；策略級規格見 `docs/FF14_MarketWatch_Plan.md`。

### 必讀順序

1. `CLAUDE.md` — 執行環境、PR workflow、技術棧、「Go 開發踩坑備忘」累積 10+ 條（吃 context 但必看）
2. `docs/FF14_MarketWatch_Plan.md` — 整體策略與設計決策依據
3. `docs/Journal.md` — 每個 M-stage 過程紀錄與 meta 反思
4. `docs/M5a_Handoff_Brief.md` — 最近完成的 brief，可當「未來 brief 寫作參考範本」
5. 其他既有 brief（M0~M3c, M5a）放在 `docs/M*_Handoff_Brief.md`

---

## 2. M0 ~ M5a 執行結果摘要

### M0 環境建立（已完成）
參考 `Journal.md` **「## M0：環境建立」**。Monorepo + go.work + docker-compose（雙 DB instance）+ urlshortener 搬遷 + ff14 骨架。

### M1 Universalis client（PR #2, 已完成）
參考 `Journal.md` **「## M1：Universalis client」+「## M1 後續修補」**。`packages/httpclient` + `internal/universalis` client + 繁中服 worlds discovery。

### M2 Wiki scraper（PR #6, 已完成）
參考 `Journal.md` **「## M2：Wiki Scraper 與 Cloudflare 攻防」+「## M2 後續：CRLF 與簡中問題」**。Cloudflare TLS workaround + 1962 物品。簡中名與繁中服遊戲內名不同的問題顯現，導向 M3a 增加 datamining CSV 翻譯。

### M3a DB + 翻譯 pipeline（PR #10, 已完成）
參考 `Journal.md` **「## M3a：DB 與翻譯 pipeline」**。Schema `items(name_cn/name_tc/name_en)` + 3 表 + `latest_market` view + 雙來源 CSV pipeline（並行 errgroup）+ 5 個 debug endpoints + 5 個 integration tests。

### M3b chi Router + Service + Query API（PR #14, 已完成）
參考 `Journal.md` **「## M3b：chi Router、Service 層、Query API」**。chi router + middleware stack + service 層 + 4 個 query endpoints（cursor pagination + filters）+ ROI → revenue rename + HQ 路徑加入公式。

### M3c Admin Endpoints + Bearer Auth + 移除 Debug（PR #17, 已完成）
參考 `Journal.md` **「## M3c：Admin Endpoints、Bearer Auth、Debug Endpoints 退場」**。Bearer auth middleware + 4 個 admin endpoints + 7 個 debug endpoints 全清。defer `context.Background()` 的 dangling job bug fix 是這 stage 重要 catch。執行過程踩到 context overflow + 1M context credit error，**詳見 Journal「## Meta：Session 中斷 + 1M Context 風波」+「## 改進方向」**——未來大型 M-stage 啟動前要確認 Effort=medium、Model 顯式選 Sonnet。

### M5a 前端 setup + Dashboard + Items 列表（PR #21, **待 merge**）
> Journal 還沒收錄，補在這。

- 選擇 **htmx + templ + Tailwind CSS v4 standalone**（無 npm/Node 依賴）、全部編譯進同 Go binary
- `internal/web/` package：4 個 templ（layout / dashboard / items / items_table）+ handlers + embed
- Dashboard 顯示 revenue 排行榜 top 50；Items 列表含職業 filter + cursor pagination 的 htmx 局部更新
- WebHandler 用 `dashboardGetter` / `itemLister` interfaces（延續 M3a/M3c ISP pattern）coverage 67.8%
- 已修一個 bug：原本 items.templ 內 hardcoded 一份簡中職業名 slice、跟 `wiki.JobLocalesByCode` 重複且 7/8 個名稱錯。Fix 後改用 `wiki.JobLocalesByCode[code].NameTC`，新檔 `internal/web/jobs.go` 宣告 `craftingJobsOrdered` 為 single source of truth
- **截圖已由 user 補進 PR description**
- 4 個 deviation 全合理：Tailwind v4（standalone latest binary 已是 v4）、interface pattern、go get workspace 補 mod tidy、generated templ 要 commit
- 4 個 CLAUDE.md backfill 還沒做（見 §3 outstanding）

---

## 3. M5b 任務說明（**下一個要做**）

### 3.1 目標

延續 M5a 完成剩下 2 個頁面：
1. **Item 詳情頁** `/items/{id}`：顯示 item 完整資料（三語名、level、job、category） + 當前 latest market 數值 + 過去 N 天價格 history chart
2. **Admin 頁面** `/admin`：token 輸入（localStorage）+ 3 個 scrape 按鈕（wiki / prices / translations）+ 結果顯示 + recent jobs 表

### 3.2 範圍

| 路徑 | 新增/修改 |
|---|---|
| `apps/ff14-marketwatch/internal/web/item_detail.templ` | 新增 |
| `apps/ff14-marketwatch/internal/web/admin.templ` | 新增 |
| `apps/ff14-marketwatch/internal/web/handlers.go` | 加 `ItemDetailHTML`、`AdminHTML` handler |
| `apps/ff14-marketwatch/internal/web/jobs.go`（或新檔） | 可能要加 history 資料轉換 helper |
| `apps/ff14-marketwatch/cmd/api/main.go` | 註冊 `/items/{id}`、`/admin` route |
| `apps/ff14-marketwatch/internal/web/handlers_test.go` | 補 2 個 handler smoke tests |

不要做：
- ❌ 動 backend API（既有 `/api/v1/*` 不動）
- ❌ Server-side admin auth（前端 admin 頁面用 localStorage 存 token，靠既有 backend bearer auth middleware 驗證）
- ❌ 任何 user 帳號系統 / login form（v1 沒有 user 概念）
- ❌ npm / Node
- ❌ 動 urlshortener

### 3.3 待你拍板的決策（M5b 啟動前）

**Chart 怎麼畫？三個選擇：**

| 方案 | 描述 | 優缺 |
|---|---|---|
| (A) 純 SVG server-side 算 | templ 內 server-side 算座標、輸出 SVG `<path>` | ✓ 無 JS 依賴；✗ 沒互動（hover 顯示數值要 JS） |
| (B) uPlot CDN | 加 `<script src="https://unpkg.com/uplot...">`，client-side 渲染 | ✓ ~10KB、互動好；✗ CDN 依賴 |
| (C) Chart.js CDN | 同上但功能多 | ✓ 範例多；✗ ~200KB |

**Admin 頁面 token 存哪？**

- (A) **localStorage**（推薦）：頁面載入時讀，沒 token 就 prompt
- (B) sessionStorage：tab 關掉就失效
- (C) URL query param：醜且洩漏

**Admin 觸發 scrape UX**：

按下「Scrape Wiki」按鈕後 30-60 秒沒回應、瀏覽器會顯示載入轉圈。要不要：
- (A) 簡單 button disable + loading text（最簡單）
- (B) htmx 的 indicator + polling（半複雜）
- (C) WebSocket 即時更新（過度設計）

預設用 (A) 即可。

### 3.4 M5b brief 還沒寫

下一個 session 開頭就是「寫 M5b brief」。可以照 `M5a_Handoff_Brief.md` 結構走（§0~§8）。**brief 長度盡量控在 300-400 行**，吸取 M3c 教訓。

---

## 4. M6 → M7 → M4 任務說明（未來規劃）

### 4.1 M6 部署（fly.io）

**目標**：把 ff14-marketwatch 部署到公開網址，履歷上能附 demo URL。

- 平台：**fly.io**（free tier 夠用、Go 友善、跟 plan §11 「部署：fly.io 或 Railway」對齊）
- 需要的事：
  - `fly.toml` 設定（單一 service、ENV 設定、health check）
  - PostgreSQL：fly.io managed PG 或外接（Neon / Supabase free tier）
  - Secrets 管理：`ADMIN_TOKEN`、`DATABASE_URL`、`WIKI_USER_AGENT`、`UNIVERSALIS_USER_AGENT`、`TRANSLATION_TC_CSV_URL`、`TRANSLATION_EN_CSV_URL`
  - 第一次部署後手動觸發 admin scrape 把資料灌進去
  - GitHub Actions CD（push main 自動 deploy）
- 預估 ~6h

### 4.2 M7 Polish（ADR + README + 架構圖 + 截圖）

**目標**：把 GitHub repo 變成 portfolio 等級，面試官打開就能看懂。

- **ADRs**（4-6 篇 `docs/adr/0001-*.md`）：
  - 0001 Monorepo 選 Go workspaces 而非 single module
  - 0002 PostgreSQL + sqlc + goose 而非 GORM
  - 0003 chi 而非標準 ServeMux 或 gin
  - 0004 htmx + templ 而非 React SPA
  - 0005 Wiki 採 rendered HTML 而非 wikitext（M2 discovery 結論）
  - 0006 Revenue 而非 ROI（v1 未含成本，已在 plan §13.6 預留 v1.x 路線）
- **README**：專案介紹、demo URL、screenshots、tech stack、quickstart（make dev-up）、deployment、架構圖連結
- **架構圖**（Mermaid，GitHub render）：
  - 元件圖（wiki / Universalis / postgres / ff14 binary 內含 cron / web / API）
  - 資料流圖（scrape → DB → query → render）
- 預估 ~3-4h

### 4.3 M4 Scheduler（最後，可選）

**目標**：讓 prices scrape 每 30 分鐘自動執行（不再靠手動 admin endpoint）。

- 用 `github.com/robfig/cron/v3`，內建在 main.go 同 process
- `cron.AddFunc("*/30 * * * *", scraperSvc.ScrapePrices)`
- 多 instance 部署用 `pg_try_advisory_lock(jobIDHash)` 防重複（v1 single instance 不需要、但寫進去更穩）
- Wiki scrape 不排程（半靜態資料、人工觸發）
- Translation sync 不排程（CSV 改版才需要）
- 預估 ~4-6h

**順序為什麼這樣**：詳見 `Journal.md` **「## 改進方向」+ Handoff 對話中前面討論**。簡述：M5（前端）→ M6（部署 demo URL）→ M7（最終 polish 一次到位）→ M4（純後端自動化，履歷上一句話的事）。

---

## 5. 重要決策、假設、技術選擇

**技術棧表 + Module paths**：`CLAUDE.md` **「## 技術棧」** 完整列表，不重複。

**v1 範圍限制**：`CLAUDE.md` **「## ff14-marketwatch 核心設計決策」**：繁中服陸行鳥 DC only、籌備物品總表半靜態人工觸發、價格才排程更新。

**Revenue vs ROI 命名**：`Journal.md` **「## M3b：chi Router、Service 層、Query API」** 第二段交代了為什麼從 ROI 改成 revenue（沒含成本就不是 ROI）+ 加入 HQ 路徑公式。Plan §13.6 預留 v1.x recipe-based 真實 ROI。

**Schema 三語欄位**：`items.name_cn`（wiki authoritative，必填）/ `name_tc`（datamining CSV 繁中，nullable）/ `name_en`（datamining CSV 英文，nullable）。詳見 `Journal.md` **「## M3a：DB 與翻譯 pipeline」** 與 plan §6。

**Job names**：`wiki.JobLocalesByCode` 是 single source of truth，含 8 個製作職業的 NameCN / NameTC / NameEN。M5a fix 後 web 層也用這個，**不要再 hardcode 任何職業名**。

---

## 6. 檔案結構與關鍵路徑

整體結構見 `CLAUDE.md` **「## Monorepo 結構」**。M3a 後實際更詳細的結構（含 `internal/db/`、`internal/translation/`、`internal/web/` 等）見 `FF14_MarketWatch_Plan.md` **§3「Monorepo 目錄結構」**。

**M5b 會碰到的關鍵檔案**：

```
apps/ff14-marketwatch/
├── cmd/api/main.go                       # chi router 註冊（要加 /items/{id} 和 /admin）
├── internal/
│   ├── web/                              # 前端（M5a 建）
│   │   ├── layout.templ                  # base layout（有 nav，要加 /admin 連結）
│   │   ├── dashboard.templ               # M5a
│   │   ├── items.templ                   # M5a
│   │   ├── items_table.templ             # M5a partial
│   │   ├── jobs.go                       # craftingJobsOrdered（M5a fix 加的）
│   │   ├── handlers.go                   # 要加 ItemDetailHTML、AdminHTML
│   │   ├── handlers_test.go              # 要加對應 smoke tests
│   │   ├── embed.go                      # static FS
│   │   └── static/{tailwind.css, htmx.min.js}
│   ├── service/
│   │   ├── items.go                      # 含 Get(ctx, id, world) → *ItemDetail（含 latest market）
│   │   │                                 # 含 History(ctx, id, world, days) → *ItemHistory
│   │   │                                 # M5b 直接呼叫這兩個
│   │   ├── scraper.go                    # M3c：ScrapeWiki / ScrapePrices / SyncTranslations / ListJobs
│   │   │                                 # M5b admin 頁直接呼叫
│   │   └── dashboard.go
│   ├── handler/                          # JSON API handlers（不要動）
│   ├── middleware/auth.go                # M3c bearer auth（M5b admin 頁的 POST 觸發 scrape 會經過）
│   ├── db/                               # sqlc generated
│   └── wiki/jobs.go                      # JobLocalesByCode 在這
└── web-src/input.css                     # Tailwind input
```

**templ 工作流程**：寫完 `.templ` 跑 `make templ-gen`（或直接 `templ generate`）產出 `*_templ.go`，**兩個都要 commit**。

---

## 7. 已知問題與注意事項

### 7.1 Outstanding follow-ups（merge M5a 後該做）

1. **4 個 CLAUDE.md backfill PR**（M5a review 提出，還沒做）：
   - Tailwind v4 CSS-first config（standalone CLI latest 已是 v4）
   - templ `go get` 在 workspace mode 不更新 `go.mod`（同 M3b 規則但 templ specific）
   - `*_templ.go` 要 commit、不 gitignore（generated code 通則）
   - 把 M5a 的 `dashboardGetter` / `itemLister` 案例加進 CLAUDE.md 既有「同原則也適用 handler 層」那條，作為第三個 ISP 應用案例
2. **Cursor 程式碼重複**：`internal/handler/cursor.go`（M3b）跟 `internal/web/handlers.go`（M5a）各有一份 `cursorPayload` + encode/decode。M5b 之後 chore PR refactor 共享。
3. **清舊 branch**：merge M5a 後 `git branch -d docs/m5a-brief feat/m5a-frontend-setup`
4. **[Future work] urlshortener 併入同一套 Render Blueprint 部署**：M6b 起 ff14-marketwatch 用 repo root 的 `render.yaml`（Render Blueprint）部署到 Render（見 `docs/M6b_Handoff_Brief.md`）。日後希望把 monorepo 內的 **urlshortener 也改用同一份 root `render.yaml`**——在其 `services[]` 增加一個 service block（`name: urlshortener`、`dockerfilePath: apps/urlshortener/Dockerfile`、`dockerContext: .`、對應的 `envVars`），讓整個 repo 的部署設定集中在單一 Blueprint manifest、兩個 app 用同一套方式管理與 review。
   - 前提認知：**Render Blueprint 檔必須位於 repo root 且檔名為 `render.yaml`**（平台硬性要求，無法像 fly.toml 那樣 co-located 到 app 目錄），所以 root 的 `render.yaml` 本來就是「整個 monorepo 的部署清單」，多 app 靠檔內多個 service block 區分（各自 `name` + `dockerfilePath` 指向所屬 app）。
   - 遷移時注意：urlshortener 目前若為 Render dashboard 手動管理，改用 Blueprint 前要確認不會與既有 dashboard service 衝突（同名/重複）。
5. **[Future work] `/admin` 頁面加遮蔽**：目前 `/admin` HTML 頁**公開可見**（M5b 決策：動作靠 bearer token 擋、`/admin/jobs-table` 唯讀公開，但頁面 UI 與 job 歷史任何訪客都看得到）。M7 polish 時加一層遮蔽讓訪客連 admin UI 都看不到。候選做法：頁面載入檢查 localStorage 有無 token、無則只顯示 token 輸入框不 render 功能區；或給 `/admin` 與 `/admin/jobs-table` route 加輕量 gate。可一併把 admin token 從 **localStorage 改 sessionStorage**（關 tab 即清，降低共用機器明文持久化風險，見與使用者的 M6b 部署對話）。

### 7.2 Go 開發踩坑備忘
完整見 `CLAUDE.md` **「### Go 開發踩坑備忘（累積中）」**，10+ 條（go:embed `..`、Docker GOWORK go mod tidy、goose SetBaseFS path、ISP for testability、go get workspace、sqlc NUMERIC 型別、chi RealIP deprecated、CORS preflight、defer context.Background()、sql.Null* DTO）。**M5b 啟動的執行模型一定要讀過**。

### 7.3 Workflow 已驗證的協議

- **編輯檔案前確認 VS Code 沒開該檔或切前景**：避免 file watcher race。詳見 `Journal.md` **「## Meta：file race 真相揭曉」**
- **Sandbox 不可信、以 VS Code 為準**：`wc -l` / `grep` 在 sandbox 可能讀 stale cache。用 user VS Code terminal 確認
- **PR description 全文貼回對話**：sandbox 看不到 private GitHub PR description。CLAUDE.md「PR 規則」已寫成 SOP

### 7.4 Claude Code 設定提醒

- **Effort=medium、Model=Sonnet（非 auto）** —— 大型 M-stage 啟動前必確認。Effort=high 會強拉 1M context、沒 usage credits 就炸。詳見 `Journal.md` **「## Meta：Session 中斷 + 1M Context 風波」+ 「## 改進方向」**
- **Context > 70% 強制 `/compact`**（不是建議）—— 每完成 1 commit 後檢查
- **brief 長度控在 300-400 行**：吸取 M3c 500+ 行 context 教訓

### 7.5 Plan 文件中的 v1.x 路線
詳見 `FF14_MarketWatch_Plan.md` **§13「爬蟲深度延伸」**，已列 6 個方向（個別物品頁深爬、diff detection、多來源整合、籌備補給品列表、wiki 自動偵測改版、recipe-based 真實 ROI）。M4-M7 完成後若想繼續 v1.x，從這裡挑。

---

## 8. 給新 session 第一句話的建議 prompt

```
請讀 docs/handoff.md 與其中提到的所有檔案（CLAUDE.md、Journal.md、
FF14_MarketWatch_Plan.md、最新 M*_Handoff_Brief.md）。然後告訴我你的理解：
1. 目前 M5a PR #21 還沒 merge，merge 後最關鍵 outstanding 是什麼？
2. M5b 你會問我哪 2-3 個 scope 問題？
3. 你是否準備好 follow §7.4 的 Claude Code 設定建議？

確認你都讀過 + 回答這 3 題後，我們再開始 M5b 規劃。
```
