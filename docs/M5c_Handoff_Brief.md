# M5c Hand-off Brief: Items 列表修正（職業名顯示 + 職業/等級排序 + offset 編號分頁）

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付一支 `feat/m5c-items-list-fixes` PR，CI 全綠、§5 驗收條件全部 ✓ + PR description 全文貼回對話。
> **來源**：使用者試用 M5b 後回報的 3 個 items 頁面問題。純前端 + web 層 query，**不動 `/api/v1/*` JSON API contract**。

---

## 0. Claude Code 設定 + 先讀這些

**啟動前確認**：Effort=medium、Model 顯式選 Sonnet；Context > 70% 強制 `/compact`。

動工前讀：
1. `CLAUDE.md` —「Go 開發踩坑備忘」全段（特別：**新增/改 `.templ` 用到新 Tailwind class 一定要重跑 `make tailwind-build` 並 commit `tailwind.css`**、`*_templ.go` 要 commit、web handler ISP、job code 是 single source of truth 不 hardcode 職業名）
2. `apps/ff14-marketwatch/internal/db/query/items.sql` — 既有 `ListItemsFiltered`（cursor 版，本 brief **保留不動**，另加新 query）
3. `apps/ff14-marketwatch/internal/service/items.go` — `ListParams` / `ListResult` / `List`（cursor 版，JSON API 仍用它）
4. `apps/ff14-marketwatch/internal/web/handlers.go` — `parseItemsParams` / `toItemRows` / `ItemRow` / cursor helpers
5. `apps/ff14-marketwatch/internal/web/items.templ` + `items_table.templ` — filter form 與 table partial（含目前的「下一頁」按鈕）
6. `apps/ff14-marketwatch/internal/web/jobs.go` + `internal/wiki/jobs.go` — `craftingJobsOrdered` 與 `JobNameTC`

---

## 1. 目標

修正 items 列表三個問題：

1. **職業欄顯示中文名**：目前顯示 `CRP`，要顯示「木工師」（跟 dashboard 一致）
2. **改排序**：目前 `ORDER BY id`（不直觀），改成**職業分組（篩選器的職業順序）+ 同職業內等級低到高**
3. **分頁改 offset + 編號跳頁**：目前 cursor「下一頁」按下後濾鏡失效（其他職業冒回來）；改成 offset 分頁 + 頁碼連結（可點「7」跳第 7 頁），濾鏡在翻頁時保留

**關鍵架構限制**：`service.ItemService.List`（cursor 版）被 **web 頁與 JSON API `/api/v1/items` 共用**。改 `ORDER BY` 會弄壞 JSON API 的 id-cursor。因此 **web 走新的 offset 查詢/方法，JSON API 的 cursor 路徑完全不動**。

---

## 2. 範圍

### 2.1 In scope

| 路徑 | 改動 |
|---|---|
| `internal/wiki/jobs.go` | 新增 canonical `CraftingJobsOrdered []string`（8 個 code 的排序，single source of truth）|
| `internal/web/jobs.go` | `craftingJobsOrdered` 改引用 `wiki.CraftingJobsOrdered`（不再各自維護一份）|
| `internal/db/query/items.sql` | 新增 `ListItemsPaged`（offset + 新排序 + job_order 參數）與 `CountItemsFiltered`；`ListItemsFiltered` **不動** |
| `internal/service/items.go` | 新增 `ListPaged(ctx, params) → *PagedResult`（含 items + total count）；`List`（cursor 版）**不動** |
| `internal/web/handlers.go` | `parseItemsParams` 解析 `page`（非 cursor）；`ItemRow` 加 `JobNameTc`；`toItemRows` 填 `wiki.JobNameTC`；建分頁 view model；`ItemsHTML`/`ItemsTableHTML` 改呼叫 `ListPaged` |
| `internal/web/pagination.go`（新檔）| `buildPageWindow(current, total int) []PageLink` 純函式（頁碼視窗 + 省略號），可單測 |
| `internal/web/items_table.templ` | 職業欄 `{ row.Job }` → `{ row.JobNameTc }`；「下一頁」按鈕換成編號分頁元件 |
| `internal/web/items.templ` | filter 變動時 page 重設為 1；初次渲染帶分頁 |
| `internal/web/static/tailwind.css` | 用到新 class → **重跑 `make tailwind-build` 並 commit** |
| 測試 | service `ListPaged`（offset/count/排序）、`buildPageWindow` 邊界、web smoke（職業名、翻頁保留濾鏡）|

### 2.2 Out of scope（不要做）

- ❌ 動 `/api/v1/*` JSON API：`ListItemsFiltered`、`service.List`（cursor 版）、`internal/handler/items.go` 全部不動
- ❌ 改 DB schema / 存入方式（職業名是**顯示層轉換**，DB 續存 code）
- ❌ 動 dashboard / 詳情頁 / admin / service 其他方法 / urlshortener
- ❌ 前端 JS 分頁（用 server-rendered htmx 編號連結，不引入 JS）

---

## 3. 設計細節

### 3.1 Q1 — 職業名顯示（顯示層轉換）

DB 續存 `job` code（`CRP`）——它是篩選 WHERE、API、排序的正規鍵。轉換照 dashboard 既有做法：
```go
// handlers.go
type ItemRow struct { ID int64; NameTc, NameCn string; Level int32; Job, JobNameTc string }
// toItemRows 內：
JobNameTc: wiki.JobNameTC(it.Job),
```
`items_table.templ` 職業欄改 `{ row.JobNameTc }`。**不要 hardcode 職業名**（CLAUDE.md 規則）。

### 3.2 Q2 — 職業分組 + 等級排序

canonical 職業順序放 `wiki`（讓 SQL 與前端共用同一來源）：
```go
// wiki/jobs.go
var CraftingJobsOrdered = []string{JobCRP, JobBSM, JobARM, JobGSM, JobLTW, JobWVR, JobALC, JobCUL}
```
`web/jobs.go` 的 `craftingJobsOrdered` 改成 `= wiki.CraftingJobsOrdered`（消除重複）。

新 query 用 `array_position` 依傳入的職業順序排序（**順序來自 Go 參數,不在 SQL hardcode**）：
```sql
-- name: ListItemsPaged :many
SELECT * FROM items
WHERE
    (sqlc.narg('job')::text IS NULL OR job = sqlc.narg('job')) AND
    (sqlc.narg('min_level')::int IS NULL OR level >= sqlc.narg('min_level')) AND
    (sqlc.narg('max_level')::int IS NULL OR level <= sqlc.narg('max_level')) AND
    (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')) AND
    (sqlc.narg('name_contains')::text IS NULL OR name_cn ILIKE '%'||sqlc.narg('name_contains')||'%' OR name_tc ILIKE '%'||sqlc.narg('name_contains')||'%')
ORDER BY array_position(sqlc.arg('job_order')::text[], job), level, id
LIMIT sqlc.arg('page_limit')::int OFFSET sqlc.arg('page_offset')::int;

-- name: CountItemsFiltered :one
SELECT count(*) FROM items
WHERE
    (sqlc.narg('job')::text IS NULL OR job = sqlc.narg('job')) AND
    (sqlc.narg('min_level')::int IS NULL OR level >= sqlc.narg('min_level')) AND
    (sqlc.narg('max_level')::int IS NULL OR level <= sqlc.narg('max_level')) AND
    (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')) AND
    (sqlc.narg('name_contains')::text IS NULL OR name_cn ILIKE '%'||sqlc.narg('name_contains')||'%' OR name_tc ILIKE '%'||sqlc.narg('name_contains')||'%');
```
排序語意：**先職業分組（篩選器順序 木工師→…→烹調師）、同職業內等級低到高、`id` 當穩定 tiebreaker**。選單只選單一職業時，該頁自然就是純等級遞增。跑 `sqlc generate`。

> 註：`ListItemsPaged`/`CountItemsFiltered` 的 WHERE 與 `ListItemsFiltered` 重複是刻意的（後者要留給 JSON API 的 cursor 路徑）。

### 3.3 Q3 — offset 編號分頁

service 新方法（不動 cursor 版 `List`）：
```go
type PagedParams struct {
    Job, Category, NameContains sql.NullString
    MinLevel, MaxLevel          sql.NullInt32
    Page, PageSize              int32   // Page 從 1 起
}
type PagedResult struct {
    Items      []db.Item
    TotalCount int64
    Page       int32
    TotalPages int32
}
func (s *ItemService) ListPaged(ctx context.Context, p PagedParams) (*PagedResult, error) {
    // 驗證 Page>=1、PageSize 1~200；offset=(Page-1)*PageSize
    // total := CountItemsFiltered(...); items := ListItemsPaged(..., JobOrder: wiki.CraftingJobsOrdered, PageLimit: PageSize, PageOffset: offset)
    // TotalPages = ceil(total/PageSize)（至少 1）
}
```
handler：
- `parseItemsParams` 改解析 `page`（預設 1；`< 1` 視為 1），移除 web 端 cursor 解析
- **filter 變動 → page 重設 1**：filter form 的 `hx-get` 不帶 `page`（等同 page=1）
- 分頁連結帶齊當前濾鏡：`hx-get="/items/table?job={job}&minLevel={..}&maxLevel={..}&page={k}"`、`hx-target="#items-table"`、`hx-swap="outerHTML"`
- 頁碼視窗用純函式（放 `pagination.go`，比照 `chart.go` 的「純函式 + view struct」）：
```go
type PageLink struct { Page int; IsCurrent, IsEllipsis bool }
func buildPageWindow(current, total int) []PageLink // 例：1 … 5 6 [7] 8 9 … 40
```
邊界：total<=1 不顯示分頁；current 夾在 [1,total]；window 例如 current±2 + 首末頁 + 省略號。

`items_table.templ`：把原本的「下一頁」button 區塊換成 `for _, pl := range pageLinks { ... }` 渲染頁碼（current highlight、ellipsis 不可點）。partial 要收到 pageLinks + 當前濾鏡字串。

### 3.4 為什麼不動 JSON API

`service.List`（cursor）+ `ListItemsFiltered`（`ORDER BY id`）是 `/api/v1/items` 的既有 contract；id-cursor 只在 id 排序下正確。web 改新排序若共用會弄壞它。故 web 完全走 `ListPaged`/`ListItemsPaged`，JSON API 原樣保留。web 端的 `cursorPayload`/`encodeCursorStr`/`decodeCursorStr` 若確認 web 不再用可移除（**先確認 JSON API handler 沒引用 web 版**；handler 有自己的 `internal/handler/cursor.go`，兩者獨立）。

---

## 4. 執行步驟

1. `git checkout main && git pull && git checkout -b feat/m5c-items-list-fixes`
2. `wiki.CraftingJobsOrdered` + `web/jobs.go` 改引用 → `go build ./...`。commit：`refactor(wiki): add canonical CraftingJobsOrdered`
3. `items.sql` 加 `ListItemsPaged` + `CountItemsFiltered` → `sqlc generate` → build。commit：`feat(db): paged+sorted items query and count`
4. `service.ListPaged` + `PagedParams/PagedResult` + 測試。commit：`feat(service): offset-paged item listing with total count`
5. `pagination.go` `buildPageWindow` + 單測（邊界：1 頁、少頁、多頁中段/首末）。commit：`feat(web): page window helper`
6. handler（`ItemRow.JobNameTc`、`toItemRows`、`parseItemsParams` page、`ItemsHTML`/`ItemsTableHTML` 改 `ListPaged` + 傳分頁 view model）。commit：`feat(web): wire offset pagination and job name display`
7. `items_table.templ`（職業欄改 `JobNameTc`、下一頁→頁碼）+ `items.templ`（filter 重設 page=1）→ `make templ-gen` → **`make tailwind-build`（有新 class）** → 兩者 + tailwind.css 都 commit。commit：`feat(web): numbered pagination UI and localized job names`
8. smoke tests（見 §5）。commit：`test(web): items list sorting, job name, filtered pagination`
9. `cd apps/ff14-marketwatch && go mod tidy && make build && make test && make lint`
10. `make dev-up` 瀏覽器手動驗證（§5.4）→ push → `gh pr create --fill --base main`。**不自己 merge。**

Context checkpoint：Step 4、Step 7 後檢查 context，>70% 就 `/compact`。

---

## 5. Acceptance Criteria

### 程式 / 測試
- [ ] `make build` / `make test` / `make lint` 全綠；`go mod tidy` 無遺漏
- [ ] `internal/web` coverage 不低於現況（~62%）
- [ ] `ListItemsFiltered`、`service.List`、`internal/handler/items.go`（JSON API）**未被修改**
- [ ] `buildPageWindow` 有單測涵蓋 1 頁 / 少頁 / 多頁首末中段

### HTTP / 行為
- [ ] `GET /items` 職業欄顯示中文（如「木工師」）不是 `CRP`
- [ ] 排序：未篩選時依職業順序分組、同職業內等級遞增；單職業篩選時整頁等級遞增
- [ ] `GET /items/table?job=CRP&page=2` 回的**仍全是該職業**（濾鏡在翻頁保留 → 原 bug 修掉）
- [ ] 頁碼可跳頁：`GET /items/table?job=CRP&page=3` 直接到第 3 頁
- [ ] `GET /api/v1/items?limit=5`（cursor 版）仍正常、行為不變

### 瀏覽器手動
- [ ] `/items` 選「木工師」→ 列表只剩木工師、職業欄中文、等級遞增
- [ ] 按頁碼「2」「3」→ 內容仍是木工師（濾鏡沒掉）；點物品名仍連到 detail 頁（#27 的連結不被破壞）
- [ ] 換職業篩選 → 自動回第 1 頁
- [ ] 截圖 1 張（篩選 + 分頁列）附 PR

### PR
- [ ] PR description 全文貼回對話 + §5 結果 + 截圖（無頭瀏覽器不可用時，改貼 `curl` HTML 佐證 + 註記，比照 #27）

---

## 6. 風險與升級

| 訊號 | 處理 |
|---|---|
| 頁碼連結按下濾鏡又掉 | 確認每個頁碼 `hx-get` 都帶了 job/minLevel/maxLevel（Q3 根因就是這個）|
| 排序沒生效 / job_order 型別錯 | 確認 `array_position($1::text[], job)`、service 傳 `wiki.CraftingJobsOrdered`；sqlc 生成的參數型別是 `[]string` |
| 按新 class 沒樣式（分頁列無色）| CLAUDE.md 踩坑：重跑 `make tailwind-build` 並 commit `tailwind.css` |
| 動到 JSON API 才發現 service.List 共用 | 停手：web 只能用新增的 `ListPaged`，不改 `List` |
| 無頭瀏覽器缺 → 無法截圖 | 比照 #27：curl 驗 HTML + 誠實註記，請使用者肉眼確認 |

## 7. 完成後回報
PR URL + PR description 全文 + §5 結果 + 截圖/curl 佐證 + 任何偏離決策 + 建議回填 CLAUDE.md（offset 分頁 + 頁碼 window helper、web/JSON 兩套 list 並存的理由）。
