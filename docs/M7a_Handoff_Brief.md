# M7a Hand-off Brief: Portfolio polish — ADR + 雙語 README + Mermaid 架構圖

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付 `feat/m7a-docs-polish` PR，內含 6 篇 ADR + 改寫後的雙語 README + 2 張 Mermaid 架構圖，CI 全綠、§5 驗收 ✓、PR description 全文貼回對話。
> **M7 拆兩支**：M7a（本檔，敘事/決策文件）+ M7b（`openapi.yaml`，取材自 API 程式碼）。**本檔不做 OpenAPI**。
> **語言**：README 與 ADR **雙語（英文為主 + 中文區塊）**。

---

## 0. Claude Code 設定 + 先讀這些

**啟動前確認**：Effort=medium、Sonnet；**Context > 70% 強制 `/compact`**（本 stage 寫作量大，Step 之間務必檢查）。

動工前讀（取材來源，決定 ADR/README 內容正確性）：
1. `docs/Journal.md` — 每個 M-stage 的決策與插曲（ADR 的第一手依據：M2 wiki/Cloudflare、M3b chi/revenue、M5a htmx/templ、M6→M6b fly→Render pivot）
2. `CLAUDE.md` — 技術棧表、核心設計決策、「Go 開發踩坑備忘」（ADR 的技術理由）
3. `docs/FF14_MarketWatch_Plan.md` — §3 monorepo 結構、§9 前端選擇、§11 加分項清單、§13 v1.x roadmap
4. `docs/handoff.md` — 里程碑狀態、§4 M6/M7/M4、**§7.1 future-work（本 stage 不納入,但要知道存在避免誤寫成已完成）**
5. `README.md` 現況 — M6b 已加 Deployment 小節,要**整併不要蓋掉**
6. `apps/ff14-marketwatch/` 目錄結構 + `cmd/api/main.go` route 註冊 — 讓架構圖與 README 的元件/資料流**符合現況**

⚠️ **務必反映現況、不要憑舊資訊寫**：
- 部署平台是 **Render + Neon**（不是 fly.io;M6 fly 是被 pivot 掉的紀錄）
- **排程(cron)還沒實作**（M4 待辦）——價格更新目前是**手動 / admin 頁觸發**;架構圖若畫 scheduler 要標「planned (M4)」
- v1 是 revenue 非真實 ROI

---

## 1. 目標

把 repo 變成面試官打開就能看懂的 portfolio 等級：

1. **6 篇 ADR**（`docs/adr/`）記錄關鍵架構決策與取捨
2. **雙語 README**（英文主體 + 中文區塊）：介紹、live demo、截圖位、tech stack、quickstart、部署、架構圖、ADR 索引
3. **2 張 Mermaid 架構圖**（GitHub 原生 render）：元件圖 + 資料流圖

---

## 2. 範圍

### 2.1 In scope（模型交付）

| 路徑 | 內容 |
|---|---|
| `docs/adr/0000-template.md` | ADR 範本（Context / Decision / Consequences / Status + 中文摘要區塊）|
| `docs/adr/0001..0006-*.md` | 6 篇 ADR（見 §3.1）|
| `docs/adr/README.md` | ADR 索引（列出 6 篇 + 一句話摘要）|
| `README.md` | 改寫成完整雙語 portfolio README（§3.2）;整併既有 Deployment 小節 |
| Mermaid 圖 | 嵌在 README（```mermaid 區塊,GitHub 直接 render）(§3.3) |
| `docs/ROADMAP.md` | 產品 roadmap（plan §13 v1.x）+ 工程 known-limitations / future-work（§3.4）;README 連過去、本體保持精簡 |

### 2.2 Out of scope（不要做）

- ❌ `openapi.yaml`（M7b）
- ❌ `/metrics` / 任何 app code 改動
- ❌ **實作**任何 future-work（M4 排程、/admin 遮蔽、urlshortener 併 Blueprint、cursor 抽共用…）——這些**只記錄**進 `docs/ROADMAP.md`，本 stage 不動 code
- ❌ 截圖(模型無頭瀏覽器不可用)——README 留清楚標記的**佔位 + 指示**,由使用者補
- ❌ 動 urlshortener

---

## 3. 設計細節

### 3.1 六篇 ADR

用輕量 ADR 格式（每篇 ~40–80 行）：`# ADR-000N: Title` → `## Status`（Accepted）→ `## Context`（英文）→ `## Decision`（英文）→ `## Consequences`（英文,含 trade-off 與被否決的替代方案）→ `## 中文摘要`（3–5 句濃縮）。**英文為主體、中文只放摘要**（避免整篇雙寫）。

| # | 標題 | 取材 |
|---|---|---|
| 0001 | Go Workspaces for the monorepo (vs single module / Bazel) | plan §3 |
| 0002 | PostgreSQL + sqlc + goose (vs ORM/GORM) | CLAUDE 技術棧 + ISP/testability 踩坑 |
| 0003 | chi router (vs net/http ServeMux / gin) | Journal M3b + CLAUDE chi middleware 踩坑 |
| 0004 | htmx + templ + Tailwind (vs React SPA) | plan §9 + Journal M5a |
| 0005 | Wiki: rendered HTML + Cloudflare workaround (vs wikitext API) | Journal M2 + CLAUDE wiki 段 |
| 0006 | Revenue (售價×銷量) naming instead of "ROI" (v1 未含成本) | Journal M3b + plan §13.6 |

（可選第 7 篇：per-world 抓價 + 保留 DC 聚合的設計,M5b.0——若寫,標 0007;不強制。）
每篇 Consequences 要誠實寫代價（例:0005 Cloudflare 方案脆弱、0006 非真實 ROI、0004 無 client 端豐富互動）。

### 3.2 雙語 README

英文主體、中文放「關鍵區塊」（intro / features / quickstart 這種面向讀者的段落附中文;純技術表格不必雙寫）。建議結構：

1. **Title + one-liner**（EN + 中文一句）
2. **Live demo**：`https://ff14-marketwatch.onrender.com` + 註記 free tier 首次訪問冷啟動數十秒
3. **Screenshots**：`docs/images/` 佔位（Dashboard / Items / Item detail / Admin 四張;放清楚的 `<!-- TODO: 使用者補截圖 -->` + 指示）
4. **Features**（EN + 中文）：繁中服軍需品市場追蹤、per-world 最低價與日均銷量、revenue 排行、item 詳情 + 走勢圖、admin 手動 scrape
5. **Tech stack**（表格）：Go 1.25 / chi / pgx / sqlc / goose / templ / htmx / Tailwind v4 standalone / Neon / Render
6. **Architecture**：嵌入 §3.3 兩張 Mermaid + 一段文字說明
7. **Quickstart**（local dev）：prereqs（Go 1.25、Docker Desktop）、`make dev-up`、health check、首次灌資料（admin scrape）
8. **Deployment**：整併既有小節——Render Blueprint（root `render.yaml`）+ Neon direct + push main（CI 綠）自動 deploy;可精簡指向 `docs/M6b_Handoff_Brief.md` 細節
9. **Project structure**：monorepo 目錄樹（apps/ packages/ docs/）
10. **Architecture decisions**：連到 `docs/adr/`
11. **API**：一句「REST API under /api/v1；OpenAPI 規格見 openapi.yaml」（M7b 產出,先放路徑佔位即可）
12. **Roadmap**：一兩句帶過 + 連到 `docs/ROADMAP.md`（產品 v1.x + 工程 known-limitations,見 §3.4）——README 本體保持精簡,細節在 ROADMAP
13. **License / author**（若無 license 檔可標 “for portfolio/demo”）

### 3.3 兩張 Mermaid 架構圖（嵌 README）

**元件圖**（`graph LR/TD`）：資料源（灰機 wiki〔behind Cloudflare〕、Universalis API、datamining TC/EN CSV）→ ff14-marketwatch 單一 binary（內含：admin scrape handlers / chi Router〔web + JSON API〕/ service 層 / sqlc）→ Neon PostgreSQL；Render 託管；Browser/Interviewer → Render。**Scheduler 標「planned (M4)」或省略**（現況手動觸發）。

**資料流圖**（`flowchart` 或 `sequenceDiagram`）：admin 觸發 scrape →（wiki/Universalis/CSV 抓取）→ upsert/insert Neon → 使用者請求 → service 查詢 → templ 渲染 + htmx 局部更新。

Mermaid 用 ```` ```mermaid ```` code block（GitHub 原生 render）。語法自行 sanity-check（節點/箭頭閉合、無中文標點破壞語法——label 內用英文或簡短中文避免 parser 問題）。

### 3.4 `docs/ROADMAP.md`（雙語,英文主 + 中文摘要）

分兩區,框成「工程成熟度」而非「未完成」：

**A. Product roadmap（v1.x,取材 plan §13）**：真實 ROI（Recipe + 成本遞迴）、每日星號物品、多來源整合（XIVAPI cross-check）、擴展採集職業補給品列表、wiki 改版自動偵測。

**B. Engineering known-limitations & future work**：每條附「為什麼」——
- **Scheduler 尚未實作（M4）**:價格目前手動 / admin 觸發;規劃「external-trigger + 非同步 scrape」。**講清楚原因**（Render free 15 分休眠殺 in-process cron、同步 289s 撞 5 分鐘 handler 上限、Universalis 延遲浮動）——這條當亮點敘事,證明懂平台約束選架構。
- **`/admin` 頁未遮蔽**（動作有 bearer token 擋、UI 公開）:規劃加 gate + token 由 localStorage 改 sessionStorage。
- **urlshortener 尚未併入共用 Render Blueprint**:monorepo 部署收斂方向（root `render.yaml` 多 service block）。
- **Cursor 分頁程式碼重複**（JSON API `internal/handler/cursor.go` 與 web `internal/web/handlers.go` 各一份）:待抽共用。
- **Wiki 抓取是脆弱的 Cloudflare workaround**（DisableHTTP2 + 瀏覽器 UA;雲端 IP 會被擋、需住宅 IP 觸發）:已備 fallback（見 CLAUDE.md）。

> ⚠️ **只列「現在真的還開著」的項目**。handoff §7.1 有些**已完成**:第 1 條「4 個 CLAUDE.md backfill」本 session 已做進 CLAUDE.md、清舊 branch 屬 housekeeping——**不要**把這些寫成 future work（會變成假的待辦）。動工前用 git log / grep CLAUDE.md 核對。

---

## 4. 執行步驟

1. `git checkout main && git pull && git checkout -b feat/m7a-docs-polish`
2. `docs/adr/0000-template.md` + `0001`~`0003` + `docs/adr/README.md`（索引先放前三）。commit：`docs(adr): add ADR template and 0001-0003`
   - ⚠️ Context checkpoint：commit 後檢查,>70% 就 `/compact`
3. ADR `0004`~`0006`（+ 可選 0007）,補齊索引。commit：`docs(adr): add 0004-0006 architecture decisions`
   - ⚠️ checkpoint / `/compact`
4. 兩張 Mermaid 圖（先獨立驗語法,可暫存 `docs/architecture.md` 或直接進 README 草稿）。commit 可併入 Step 5
5. `docs/ROADMAP.md`（§3.4;**動工前先核對 §7.1 哪些已完成、不列進去**）。commit：`docs: add ROADMAP (product v1.x + engineering future work)`
6. 改寫 `README.md`（雙語 + 嵌 Mermaid + 截圖佔位 + 整併 Deployment + ADR 索引 + 連 `docs/ROADMAP.md`）。commit：`docs(readme): bilingual portfolio README with architecture diagrams`
7. 驗證（§5）→ push → PR。`make build && make test` 應仍綠（本 stage 不動 code,主要確認沒弄壞 build/沒壞連結）

---

## 5. Acceptance Criteria

### 內容
- [ ] `docs/adr/0001..0006` 存在,皆用一致範本（Status/Context/Decision/Consequences/中文摘要）,Consequences 有誠實 trade-off
- [ ] `docs/adr/README.md` 索引列出全部 ADR
- [ ] `README.md` 為雙語,含:live demo URL、screenshot 佔位、features、tech stack、Quickstart、Deployment（整併未遺失）、Mermaid 架構圖、ADR 索引連結、連到 `docs/ROADMAP.md`
- [ ] `docs/ROADMAP.md` 存在:產品 v1.x + 工程 known-limitations,每條附「為什麼」,**只列現在真的還開著的**（已完成的 §7.1 項未列）
- [ ] 2 張 Mermaid 圖嵌在 README、語法正確

### 正確性（避免舊資訊）
- [ ] 部署寫 **Render + Neon**(非 fly);排程標 **planned/M4**（不寫成已實作）;v1 標 revenue 非真實 ROI
- [ ] future-work **只記錄進 ROADMAP、不實作**;已完成的 §7.1 項（CLAUDE.md backfills 等）未被寫成待辦;未動 app code / urlshortener / openapi

### 建置 / PR
- [ ] `make build` / `make test` 綠;README 內部連結（docs/adr/…、docs/images/…）路徑正確
- [ ] Mermaid 在 GitHub PR 頁面實際 render 出來（模型無法本機 render → **在 PR 回報請使用者確認 GitHub 上圖有出來**,或模型用 mermaid CLI/線上 validator 驗語法並註記）
- [ ] PR description 全文貼回對話 + §5 結果 + 明確標「截圖待使用者補、OpenAPI 為 M7b」

---

## 6. 風險與注意

| 訊號 | 處理 |
|---|---|
| 寫作量大吃爆 context | Step 2/3 後強制 `/compact`;必要時分兩個 session（先 ADR,`/clear`,再 README+Mermaid）|
| 誤寫 fly / 誤寫 cron 已實作 | 以 handoff 里程碑 + 現況為準:Render/Neon、scrape 手動觸發、M4 未做 |
| Mermaid 語法在 GitHub 壞掉 | label 避免破壞性字元;PR 請使用者確認 render;或用 validator |
| 蓋掉既有 README Deployment | 整併而非覆寫 |
| 中文標點/雙語排版亂 | 英文主體、中文只放關鍵區塊,別整篇雙寫 |

## 7. 完成後回報
1. PR URL + PR description 全文
2. §5 acceptance 結果
3. **請使用者做的**：補 4 張截圖到 `docs/images/`、確認 GitHub 上 Mermaid 有 render
4. 任何偏離決策
5. M7b（`openapi.yaml`）下一步確認
