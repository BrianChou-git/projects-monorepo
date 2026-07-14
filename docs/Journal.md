# 開發日誌（Journal）

> 本檔案紀錄 projects-monorepo 各階段的決策、執行與插曲。
> 給未來的自己與面試官回顧用。每個 M-stage 完成後增補。

---

## M0：環境建立

最初目標是把 FF14 籌備軍需品的價格追蹤做成 portfolio 級 side project，並與既有的 urlshortener 整合成 monorepo。討論後定下三個範圍決策：v1 只支援繁中服（陸行鳥 DC，不開放 DC/World 選單）、wiki 物品清單改成 admin API 手動觸發（非每日 cron，因為軍需品總表是半靜態資料）、urlshortener 與 ff14-marketwatch 共用同一個 PostgreSQL instance 但各自獨立 database。

技術選型對齊 urlshortener 既有風格：Go 1.25 + workspaces 管理 monorepo、chi/pgx/goose/sqlc/envconfig/slog/golangci-lint 全套沿用、共用 packages 先建 stub 骨架等需要時再實作。執行交給另一個模型在 sandbox 環境跑：建立 `D:\ForCoding\GoProject\src\projects-monorepo`、搬入 urlshortener（刪 .git/.env、更新 import path 到 `github.com/BrianChou-git/projects-monorepo/apps/urlshortener`）、建 ff14-marketwatch 骨架、寫 `go.work` / `docker-compose.yml`（含 multi-DB init script）/ `Makefile` / 拆兩支 CI workflow，主動新增了 `CLAUDE.md` 與 PR template。

## M0 → M1 之間：工作模式轉折

Sandbox 是 Linux 環境、使用者是 Windows，造成驗收命令（go build / docker compose）必須在使用者本機重跑一次才有效力。討論後 M1 起改用 **Claude Code on Windows** 直接執行：指令真的跑在使用者機器、`git push` 與 `gh pr create` 直接有效、與 VS Code integrated terminal 整合順手。CLAUDE.md 因此大幅更新，新增「執行環境」「PR workflow（branch 命名表、Conventional Commits、squash merge、何時不該開 PR）」「Windows 環境注意（Git Bash、Docker Desktop、EOL）」三個段落。

## M1：Universalis client

Brief 切出 `packages/httpclient`（retry + rate limit + User-Agent 的共用 wrapper）與 `internal/universalis`（FetchSingle / FetchMulti / FetchDataCenters 三個方法）。Step 0 discovery 特別有價值：找到「陸行鳥（region=繁中服）」與「陆行鸟（region=中国）」是兩個不同 DC，差一個字會抓錯服器。8 個 worlds（伊弗利特、迦樓羅、利維坦、鳳凰、奧汀、巴哈姆特、拉姆、泰坦）後續由我在遊戲內確認無誤。

執行模型有三個合理偏離 brief 的設計：`go.mod` 加 `replace` directive 指向相對路徑（workspace-local 模組在 Docker build 必要）、FetchMulti 對單一 ID fallback 到 FetchSingle（Universalis 對 1 個 vs 多個 ID 回應結構不同的真實邊角）、Dockerfile 改用 monorepo-root context + `GOWORK=off`。三個都記到 CLAUDE.md 給未來 M-stage 參考。測試覆蓋 httpclient 81% / universalis 85%，超過 brief 設的 80% / 75% 門檻。

## M1 後續修補

Review 抓到 `types.go` 漏 `json:"listings"` tag（5 秒修）。urlshortener 跑 `make lint` 報的 3 個 gofmt 問題追查後發現是 Windows `core.autocrlf=true` 把 LF 轉成 CRLF 造成 gofmt 比對失敗，repo 內容其實正確。解法是加 `.gitattributes` 全 repo 強制 LF，PR #4 同時解掉 lint 與未來其他跨平台工具的潛在問題。期間 sandbox 留下 `.git/index.lock` 造成使用者本機 git 失敗，是我 review 操作的副作用。

到 M1 結束，repo 有 4 個合過的 PR：M1 brief（#1）、M1 實作（#2）、CLAUDE.md docker pattern + 里程碑（#3）、`.gitattributes`（#4）。

## 額外的流程與工具討論

也聊到不少 project 外的事：何時用 AskUserQuestion 蒐集多選題（規劃前期）、sub-agent vs 新對話的差異與成本、Cowork sandbox vs Claude Code 的執行語意分野、VS Code Claude Code extension 與純 terminal `claude` 的取捨（建議從 integrated terminal 開始用，extension 後續視需要再裝）、Git Bash 把反斜線當 escape 的踩坑、`git checkout` 在 autocrlf 下不會強制 rewrite working tree（要 `git rm --cached -r . && git reset --hard`）。這些都不在 brief 裡，但是真實開發頻繁遇到的摩擦點。

## M2：Wiki Scraper 與 Cloudflare 攻防

原本以為 MediaWiki API 拿 wikitext 配 regex 抽 `{{物品图标|名|id}}` 就好。Step 0 推翻整個假設 —— 主頁是 tabber、8 個職業子頁面用 Lua `{{#invoke:GCSupplyDuty}}`、真實資料藏在 `Data:GCSupplyDuty.json` 或 rendered HTML。改走 HTML 路線。緊接著踩 Cloudflare 兩層擋（Go HTTP/2 TLS fingerprint 不像瀏覽器、bot-style UA 觸發 JS challenge），靠 `DisableHTTP2 = true` + Chrome UA 才通。產出 1962 物品。

## M2 後續：CRLF 與簡中問題

review 時 urlshortener `make lint` 跳 3 個 gofmt 失敗，追到是 Windows `core.autocrlf=true` 把 LF 轉 CRLF 造成 gofmt 比對假陽性，加 `.gitattributes` 強制全 repo LF 從源頭解。另一個浮現的問題：wiki 用簡中（「软糊怪的肉」），繁中服遊戲內看到的是「布丁的肉」—— 不是簡轉繁能解的，是兩個翻譯團隊獨立決策。找到 thewakingsands/ffxiv-datamining-tc 才有繁中服官方翻譯。

## M3a：DB 與翻譯 pipeline

Schema 設 name_cn（wiki authoritative）/ name_tc / name_en（datamining CSV）三欄。意外發現 thewakingsands TC 跟 xivapi EN 兩個 datamining repo CSV 格式不同（3 行 header vs 1 行、Name index 不同），拆兩個 parser 共用 fetcher、errgroup 並行抓。四個合理 deviation：`go:embed` 不能 `..` 改在 db package 內 expose `MigrationsFS`；Docker `GOWORK=off` 需 `go mod tidy` 補 indirect checksum；sqlc concrete type 抽 `ItemUpdater` interface 才能 mock；1962 wiki 經 PK 去重變 1960 unique。TC/EN 各 100% 覆蓋。

## Meta：工作流程演進

(1) Sandbox 與 Windows 端 file race —— 三次 file 寫入詭異（types.go、M2 brief、CLAUDE.md），假說是 VS Code 以 admin 跑造成 mount 衝突，已改普通使用者待驗證。(2) Claude Code context 90%+ 品質下降，定 SOP：每 M-stage 結束 `/clear`，跨階段知識留在 CLAUDE.md / docs/ / git history。(3) Sandbox 看不到 private PR description，CLAUDE.md 加規則要求執行模型把 description 全文貼回對話。(4) CLAUDE.md 新增「Go 開發踩坑備忘」段落留 4 個 sharp edge 給未來。

## 與 Claude Code 協作的最大學習

規劃與執行是兩種能力應分開 —— 主對話負責 scope、設計、review；執行模型負責真實命令、git、PR。產出 brief 的品質決定執行結果的穩定性；scope 切得太大、acceptance 太模糊，執行模型就會擴大解釋；切得清楚，就能穩定產出 portfolio 級的程式碼與 PR 紀錄。

## M3b：chi Router、Service 層、Query API

從 `http.NewServeMux` 換 chi + middleware stack（Logger、Recoverer、Timeout、CORS），加 4 個 query endpoints（items list/detail/history、dashboard）與 service 層。Cursor pagination 用 base64-encoded JSON 不是純 ID，為未來複合排序留擴充空間。

中段碰到關鍵設計修正：dashboard 原公式 `roi_score = min_price × velocity` 被指出兩個問題 —— HQ 繳交雙倍經驗應加進公式；更根本的是「售價 × 銷量」算的是單日營業額不是真實 ROI（真實 ROI 需扣製作成本、需 Recipe 資料遞迴算、+10~15h 超範圍）。v1 誠實命名為 `revenue_nq/hq/max`、加 notes 欄位明示限制、plan §13 補 v1.x「Recipe-based 真實 ROI」路線。

四個 deviation：sqlc v1.31.0 對 `SELECT (numeric × numeric)` 型別推斷不穩，revenue 計算移到 Go service 層（SQL 只 ORDER BY 用 `GREATEST(::float8)`）；chi 對未匹配 route 的 OPTIONS 回 405，CORS preflight 用 `r.MethodNotAllowed` 判斷 OPTIONS 回 200；`chiMiddleware.RealIP` SA1019 deprecated 移除；plan 文件修正當 PR 第一個 commit、同 PR 不拆。Coverage 82.4%。

## Meta：file race 真相揭曉

三次「sandbox Write 後檔案被截斷」（types.go、M2 brief、CLAUDE.md）原假設是 VS Code admin 權限造成 mount race。改普通使用者重試 Journal append 實測：sandbox `wc -l` 顯示舊內容、VS Code 前景看是新內容。發現 VS Code 1.124.0 在背景時 file watcher 不即時、buffer 滯後；切回前景才重新讀檔。

真相：Write 成功寫入磁碟，但 sandbox mount cache 滯後、VS Code 背景 buffer 保持舊版；若 enable auto-save，VS Code foreground 觸發 save 時用舊 buffer 覆蓋磁碟新版 —— 三次截斷的真兇。admin 權限只是放大效應不是根因。

協作協議：(a) 編輯檔案前確認 VS Code 沒開該檔或切前景；(b) 大幅編輯走 Claude Code（編輯器即執行者，無 race）；(c) 不靠 sandbox 驗證 Write、請使用者從 VS Code 確認。

## M3c：Admin Endpoints、Bearer Auth、Debug Endpoints 退場

新增 bearer auth middleware（`crypto/subtle.ConstantTimeCompare`、100% coverage）、4 個 admin endpoints（scrape wiki / prices / translations + jobs 列表）、移除全部 7 個 M1/M2/M3a debug endpoints。Admin route 用 per-handler `context.WithTimeout(2*time.Minute)` 解掉 chi 全域 60s Timeout 不夠用的問題。

最有意義的 deviation 是 **defer FinishScrapeJob 用 `context.Background()` + 5s timeout** —— Step 7 E2E 才 catch 到的真實 bug：原本用 request ctx，HTTP 斷線時 defer 拿到 cancelled ctx、`s.q.FinishScrapeJob()` 立刻 return error 被 `_ =` 吞掉，留下 dangling `status="running"` row。修法用永不 cancel 的 background ctx + 自己的 timeout，確保 cleanup 一定執行。其他兩個 deviation：scraperSvc interface（handler mock 用）、scrapeJobDTO（`sql.NullInt32` 直接 marshal 會輸出 `{"Int32":42,"Valid":true}` 醜 JSON，DTO 轉 `*int32` 才乾淨）。

整體 coverage 57%（M3b 的 items/dashboard 沒寫 unit test 拉低），但 M3c 新增 code 本身 middleware 100% / admin 98%。v1 backend 至此收口：17 個 PR 走完 M0~M3c、scrape pipeline 端到端、HTTP API 完整、~150 個 test。

## Meta：Session 中斷 + 1M Context 風波

Step 6（寫 integration tests）時 context 爆 100%，連 git status 都跑不動。先從 VS Code terminal 確認 git log（Steps 1-5 都 commit 了、admin_api_test.go 寫完但沒 commit），sandbox 看檔案 351 行結尾完整不是半截。復原流程：commit 該檔案 → `/clear` → 貼 resume 咒語。

`/clear` 後新 session 卻跳 `API Error: Usage credits required for 1M context`。試 `/model` 切標準 Sonnet 沒用 —— Effort=high 會 override model 選擇強拉 1M context 模型。最後**把 Effort 從 high 改 medium + VS Code 重開 + 跑 update-config skill** 才生效。新 session 走標準 200K context 順利完成 Steps 7-8。

## 改進方向

問題分三層，**Execution model 設定是主因，brief 結構與 scope 是輔因**。

**主因（Claude Code 設定）**：Effort=high 隱性升級 1M context；帳號沒 usage credits 就會炸。改進：CLAUDE.md 新增「Claude Code 執行設定」段落，明寫「啟動前確認 Effort=medium、Model 顯式選 Sonnet 非 auto」，大型 M-stage 啟動前先檢查。

**輔因 1（scope 比 M3b 廣）**：M3c 含 middleware、service、handler、移除 debug、integration tests 五種元件，比 M3b 多一類（auth middleware 是新類別）。LOC 看似差不多但「元件多樣性」吃 context。改進：brief 元件超過 4 種就考慮拆子段（M3c.1 middleware + service / M3c.2 endpoints + tests）。

**輔因 2（brief 長度 + checkpoint 是 suggestion 不是 enforcement）**：M3c brief 500+ 行、每次 re-read 吃 context；§4 只說「建議考慮 /compact」沒強制。改進：brief 拆「核心 spec」（§0~§5 必讀）+ 「附錄」（§6~§8 需要時查）兩檔；checkpoint 升級成「每 commit 後檢查 context、超過 70% 強制 /compact」。可選更進階：建 `skills/m-stage-execute.skill.md` 把規則包成執行流程，讓 Claude Code 直接 invoke。

## M5a：前端骨架 — htmx + templ + Tailwind

前端刻意不走 React SPA，選 **htmx + templ + Tailwind v4 standalone**，全部編譯進同一支 Go binary，維持「single binary、無 Node 依賴」的部署模型。產出兩頁：Dashboard（revenue 排行榜 top 50）與 Items 列表（職業 filter + cursor pagination 的 htmx 局部更新）。WebHandler 延續 ISP，只宣告 `dashboardGetter` / `itemLister` 子集 interface，smoke test 注入 fake 不起 DB，coverage 67.8%。

一個有意思的 bug：`items.templ` 原本 hardcode 了一份簡中職業名 slice，跟 `wiki.JobLocalesByCode` 重複而且 7/8 個名稱是錯的。修法是改用 `wiki.JobLocalesByCode[code].NameTC`、新開 `internal/web/jobs.go` 把 `craftingJobsOrdered` 立為 single source of truth——這個決定後來在 M5c 又派上用場。四個 deviation（Tailwind standalone 最新版已是 v4 CSS-first、interface pattern、`go get` 在 workspace mode 要補 `go mod tidy`、generated `*_templ.go` 要 commit）全數回填 CLAUDE.md。PR #21。

## M5b.0：per-world 價格抓取（詳情頁 world 選擇器的前置）

這一站是「規劃階段先驗證程式碼」才擋下的一個隱藏地雷。使用者要詳情頁能指定 world，但翻 `ScrapePrices` 才發現它固定用 `targetWorld="陸行鳥"`（DC 聚合）寫 snapshot——DB 裡**根本沒有任何單一 world 的價格**，`service.Get/History` 雖然簽章吃 world，查具體 world 只會回空。這意味著 world 選擇器在 M5b「不動後端」的界線內做不出來。於是把後端切成獨立一站，正好套用 M3c 改進方向定下的「元件超過 4 種就拆子段」規則。

改動本身不大：`targetWorld string` → `targetWorlds []string`（index 0 是 DC 聚合、1–8 是 8 個 ChocoboWorlds），`ScrapePrices` 外層加 world 迴圈序列跑（不平行，免得瞬間爆 Universalis RPS）。**DC 聚合那筆務必保留**，否則 M5a Dashboard（寫死查「陸行鳥」）會變空。schema 不用動——`market_snapshots.world_or_dc` 是 TEXT、`latest_market` view 早就 `DISTINCT ON (item_id, world_or_dc)`，天然支援 per-world。1963 items × 9 維度 = 17667 snapshots、單次 ~289 秒。

最有價值的 deviation 是移除全局 `chi.Timeout(60s)`：模型發現它其實一直在 override admin sub-router 的 5-min timeout——`middleware.Timeout` 用 `context.WithTimeout` 包 ctx，巢狀時內層只能取「較早的 deadline」，外層 60s 永遠先到，sub-router 的 5min 是裝飾。per-world scrape 289s 因此被砍。這不只是 workaround，是修掉一個潛在 bug，改成 per-handler timeout 才正解，也回填了 CLAUDE.md。PR #24。

## M5b：Item 詳情頁 + Admin 頁

詳情頁 `/items/{id}`：三語名 + level + 職業（`JobNameTC`）+ category + world 選擇器（DC 聚合 + 8 worlds，靠 M5b.0 的資料）+ 過去 7 天的 **server-side SVG 走勢圖**。圖表決策選了純 SVG（無 JS chart library、無 CDN），`buildPriceChart([]MarketSnapshot) ChartView` 純函式扛所有座標數學、templ 只做字串插值；點數 <2 時顯示「資料不足」而非破圖——這在 M4 排程還沒上、history 多半只有 1–2 筆手動 scrape 的情況下是常態。Admin 頁 `/admin`：localStorage 存 token、3 個 scrape 按鈕用 htmx `hx-headers='js:...'` 帶 Bearer、jobs 表走未授權的 web partial（作業 metadata 非敏感，寫入動作才經既有 bearer middleware）。這是 ISP 的第 4 個應用（`itemDetailService` / `jobLister`）。coverage 61.9%。

兩個插曲：模型主動把當下踩到的坑（新 Tailwind class 要重跑 `tailwind-build`、`go:embed` compile-time 嵌入、`hx-headers` 在 templ 要用 `&quot;` escape）直接回填進了這支 feature PR——嚴格說混了 docs，但內容正確、又是 M5b 當下踩到的，接受。另一個是 Windows 環境沒有無頭瀏覽器、截圖交不出來，模型誠實註記並改用 curl 驗 server-rendered HTML；後續幾支 PR 都沿用「curl 佐證 + 誠實註記 + 請使用者肉眼確認」這個折衷。PR #26。

## M5 收尾：物品名超連結 + Items 列表三修

上線試用後冒出幾個 UX 缺口，分兩支小 PR 補。**#27** 把 dashboard 與 items 列表的物品名包成 `<a href="/items/{id}">`（先前只能手動改 URL 才進得了詳情頁）——小到 4 行，但正好再示範一次「新 class 要重跑 tailwind-build」：`hover:underline` 是新 class，沒重建 CSS 連結就沒樣式。review 時我 grep 編譯後的 `tailwind.css` 確認 `.hover\:underline` 真的進去了才放行。

**#28（M5c）** 收拾使用者回報的三個 items 頁問題：職業欄顯示 `CRP` 不是「木工師」（→ 顯示層 `JobNameTC` 轉換，DB 續存 code）、id 排序不直觀（→ 職業分組 `array_position(CraftingJobsOrdered, job)` + 同職業等級遞增）、cursor「下一頁」按下濾鏡失效（→ offset + 編號跳頁，頁碼連結帶齊 filter）。關鍵架構決策是**web / JSON API 兩套 list 路徑並存**：`service.List`（cursor）留給 `/api/v1/items` 不動，新增 `service.ListPaged`（offset）專給 web——因為改 `ORDER BY` 會弄壞 id-cursor 的正確性。職業順序抽成 canonical `wiki.CraftingJobsOrdered`，SQL 用參數帶入不 hardcode。

## Meta：M5 讓「規劃 → 執行 → 審查」三段閉環真正發揮價值

M5 這一輪，主對話（規劃 + review）與 Claude Code（執行）的分工終於穩定跑順，而且 **review 這一段擋下了好幾個「編譯過、測試綠、卻會炸」的東西**，這是整個 M5 最值得記的一課：

- **M5b.0**：規劃時先讀 `ScrapePrices` 才發現 per-world 資料根本不存在，避免 M5b 做出一個永遠空白的 world 選擇器；也在設計時就守住「DC 聚合必須保留」，否則會連坐弄空 Dashboard。
- **chi Timeout**：review 一個「順手移除全局 middleware」的 deviation，反而挖出它是修掉巢狀 timeout 的潛在 bug。
- **M5c 的 `lib/pq` 未驗證路徑**：這是最典型的一次。sqlc 在 database/sql 模式下對 text[] 參數自動塞了 `pq.Array`，而所有 service/web 測試都是 mock、模型又起不了 dev 容器——整條 `array_position(pq.Array(...), job)` 的 SQL **從沒對真 Postgres 跑過**。`make test` 全綠給的是假安心。review 抓到後要求 merge 前本機 `make dev-up` 實跑 `/items` + 職業 filter + 翻頁，確認不 500、排序對、濾鏡在，才放行。

一句話總結 M5：**mock 測試對「碰 DB 的程式碼」只能給假信心，真正的閘門是對真實環境跑一次**；而「規劃時先看程式碼、審查時不放過未驗證的假設」比把 brief 寫得多完整都更能決定成品品質。

## M6 → M6b：fly.io 撞信用卡牆，改 Render

M6 原訂部署到 fly.io，brief 都寫好、模型也產了 `fly.toml` + GitHub Actions deploy workflow（PR #31）。結果卡在最後一哩：**fly 註冊要求預刷信用卡**，不想為 side project 綁卡，改用 **Render**（免信用卡、跟既有 urlshortener 同平台），DB 續用 **Neon**（外接 serverless Postgres）。M6 fly brief 與 PR #31 保留當紀錄、不 merge——「原本要上 fly、卡在刷卡 → 改 Render」本身就是個真實決策敘事。

改平台前先查證了 Render free 對 scheduler 的痛點（15 分休眠會殺掉 in-process cron、cron job 服務要收費），確認這會影響未來的 M4 但不擋 M6b。過程中一個好的架構討論：起初想把 `render.yaml` 跟 app co-located（如 fly.toml 那樣），但查文件發現 **Render Blueprint 檔硬性規定必須在 repo root、檔名 `render.yaml`**，搬不進 app 目錄——這跟 fly 用 `--config` 指路不同。轉念：root 的 render.yaml 本來就是「整個 monorepo 的部署清單」，多 app 靠檔內多個 service block 區分。另外補了兩個實用設定：`autoDeployTrigger: checksPass`（CI 綠才 deploy，取代 fly 那套 GH Actions + token）、以及後來加的 `buildFilter`（讓 docs-only 的 merge 不再無謂觸發 redeploy）。

## M6b 上線與灌資料的攻防

首次 deploy 一次過：build 通（`dockerContext: .` 讓 `COPY packages/httpclient` 找得到）、goose 對 Neon migrate 到 v4、`/health` 綠、`Your service is live`。但真正的硬仗是**灌資料**，連環踩了三個坑：

1. **wiki 被 Cloudflare 擋雲端 IP**：從 Render 新加坡機房打灰機回 403——住宅 IP 能過、datacenter IP 被 flag。這坐實了 ADR-0005 早記的「方案脆弱」。
2. **本機直寫 Neon 撞逾時**：改從本機灌，但機器在台灣、Neon 在新加坡，每筆 upsert 都是跨海往返，1963 筆 wiki 就撞到 handler 2 分鐘上限、prices 17667 筆更是無望。這是我**給錯建議**的一次（「本機對 Neon 灌」對 write-heavy scrape 不成立）。
3. **解法：dump/restore**。發現本機 docker postgres 其實早有開發期灌好的完整資料（1963 items + 21597 snapshots + 9 world），於是 `pg_dump --data-only` 兩張表 → `psql` 串流灌進 Neon（COPY 串流跨海也快）+ `setval` 修序列。demo 立刻有資料。

期間還有兩次**憑證外洩**（使用者把 ADMIN_TOKEN 與 Neon 連線字串連密碼貼進對話），當場提醒輪替。最後試 admin 頁刷新 prices，撞上**同步 289 秒的 5 分鐘 handler 上限**——Universalis 當天降級變慢，只跑完 3 個 world（5889 筆）就逾時，job 乾淨標 `failed`（M3c 的 defer `context.Background()` 在 production 生效）。這是 M4「排程要改非同步 + external-trigger」最直接的實錘。

## M7a：ADR + 雙語 README + 架構圖 + ROADMAP

Portfolio polish 拆兩支（敘事文件 vs OpenAPI）。M7a 產 6 篇 ADR（Go workspaces / Postgres+sqlc+goose / chi / htmx+templ / wiki Cloudflare / revenue 命名，每篇誠實寫代價）、雙語 README（英文主 + 中文區塊 + 嵌 Mermaid）、2 張架構圖。使用者中途決定把 future work 從「排除」改成「用 `docs/ROADMAP.md` 記錄」——框成「known limitations + 為什麼」反而是工程成熟度的加分。brief 裡特別釘死三個「別寫錯」：部署寫 Render 非 fly、排程標 planned/M4 非已實作、v1 是 revenue 非真實 ROI；並要模型先核對 §7.1 哪些已完成、不准寫成假待辦（M5a backfills 已做進 CLAUDE.md）。

## M7b：OpenAPI 照 code 不照 plan

M7b 寫 `openapi.yaml`。這站的價值在於**規劃時先讀了實際 handler code**，抓出 API 跟 plan §7 的三個關鍵差異：回應是扁平物件、沒有 `{data,meta}` envelope；nullable 序列化兩套不一致（query 層是醜的 `{String,Valid}` 物件、admin `/jobs` 是乾淨 pointer）；錯誤一律 `{"error":...}`。brief 要求「以 handler struct 為唯一真實來源」，模型照做、還**反過來修正了 brief 導引表的錯**（`/jobs` 其實回 `{jobs,total}` 包起來、limit 是 1–100 非我寫的 bare array）。用 Go 的 kin-openapi validator 真驗過（exit 0）。順帶把「query 層 nullable 正規化」列進 ROADMAP 當 v2 breaking change。

## Meta：M6–M7 的教訓

M6–M7 把幾條 M5 學到的東西又驗證一次，也加了新的：

- **平台約束要先查、別憑記憶**：fly 刷卡、Render 休眠、Render Blueprint 必在 root、Neon direct vs pooler、buildFilter——這些都是查文件才知道的現況，寫進 brief 前先查省掉大量返工。
- **「跑在哪裡」跟「延遲」是設計約束**：灌資料的攻防全繞著「wiki 要住宅 IP、DB 寫入要跟 Neon 同區、同步長請求撞平台逾時」打轉——這三個約束直接定義了 M4 的架構（非同步 + external-trigger + 從對的地方觸發）。
- **read code before you spec**：M7b 若照 plan 寫，就會生出一份「漂亮但錯」的 OpenAPI。先讀 code 不只避錯，還讓 review 能反向修正 brief。
- **sandbox 不可信、以 file-tool / GitHub 為準**：這段大量文件編輯裡，sandbox mount 反覆出現幻影 NUL / 假截斷 / 「binary file」誤判，每次都靠 file-tool 或 GitHub render 當權威才確認磁碟其實乾淨。這條 M3a 就記過，M6–M7 又踩滿。
- **pivot 是敘事資產**：fly→Render 不是失敗，是一段「懂平台約束、為約束選方案」的好故事，正好寫進 ROADMAP 與面試。
