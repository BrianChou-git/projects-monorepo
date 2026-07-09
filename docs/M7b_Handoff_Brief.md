# M7b Hand-off Brief: OpenAPI 規格（`openapi.yaml`）

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付 `feat/m7b-openapi` PR，內含 `apps/ff14-marketwatch/openapi.yaml`（如實描述現有 `/api/v1/*` + `/health`）+ README API 小節連結更新，CI 綠、§5 驗收 ✓、PR description 貼回對話。
> **M7 第二支**：M7a（ADR/README/Mermaid/ROADMAP）已完成;本檔只做 OpenAPI。
> **最高原則：如實照程式碼寫,不要照 plan 美化。** 實際 API 跟 `plan §7` 提的不同（見 §3 三個關鍵差異）。

---

## 0. Claude Code 設定 + 先讀這些

**啟動前確認**：Effort=medium、Sonnet；Context > 70% `/compact`。

動工前**精讀**（OpenAPI 的唯一真實來源是這些檔,不是 plan）：
1. `apps/ff14-marketwatch/cmd/api/main.go` — route 註冊（確認完整 endpoint 清單、admin sub-router 的 bearer middleware）
2. `apps/ff14-marketwatch/internal/handler/items.go` — List / Get / History 的**實際 query 參數、response struct、nullable 型別**
3. `apps/ff14-marketwatch/internal/handler/dashboard.go` — Get 的參數與 response（含 `revenue_*`、`notes`）
4. `apps/ff14-marketwatch/internal/handler/admin.go` — ScrapeWiki / ScrapePrices / SyncTranslations / ListJobs 的 response + **`scrapeJobDTO`**（這層用乾淨 pointer nullable,跟 query 層不同）
5. `apps/ff14-marketwatch/internal/handler/errors.go` — `writeJSON` / `writeError`（確認**沒有 `{data,meta}` 外層**、錯誤是 `{"error":"..."}`）
6. `docs/adr/0006-*.md` — revenue 命名脈絡（`notes` 欄位文字對應）

---

## 1. 目標

產出 **`apps/ff14-marketwatch/openapi.yaml`**（OpenAPI 3.0.3 或 3.1）,如實描述所有對外 HTTP endpoint,讓面試官/工具（Swagger UI / Redoc）能讀。並把 README 的 API 小節從「佔位 note」改成連到此檔。

---

## 2. 範圍

### 2.1 In scope
| 路徑 | 內容 |
|---|---|
| `apps/ff14-marketwatch/openapi.yaml` | 完整 OpenAPI 規格（§3 endpoint 清單 + 忠實 schema）|
| `README.md` | API 小節:移除 M7a 的「OpenAPI coming in M7b」佔位,改成「REST API under `/api/v1`;spec: `apps/ff14-marketwatch/openapi.yaml`」+（可選）一句如何用 Swagger/Redoc 開 |

### 2.2 Out of scope（不要做）
- ❌ **改任何 API 程式碼**（不「順手」把醜 nullable 或缺 envelope 修掉——那是 code 改動,不是文件;只**記錄**現況）
- ❌ 不要**發明** plan §7 那種 `{data, meta}` 外層（實際沒有）
- ❌ 不動 M7a 產物（ADR/ROADMAP/Mermaid）、不動 app / urlshortener

---

## 3. 設計細節

### 3.1 三個「照 code、別照 plan」的關鍵差異（最容易寫錯的地方）

1. **沒有 `{data, meta}` envelope**：`writeJSON` 直接 encode payload。每個 endpoint 回的是**扁平物件**（如 `{items, next_cursor, total_returned}`）,不是 `{data:{...}, meta:{...}}`。plan §7 提過 envelope 但**未實作**——OpenAPI 照扁平寫。
2. **Nullable 序列化兩套、不一致**（如實各自描述,不要統一）：
   - **Query endpoints**（items / item / history / dashboard）的 nullable 欄位用**原始 `sql.Null*`** → JSON 是 `{"String":"..","Valid":true}` / `{"Int32":123,"Valid":true}` 這種**物件**（不是 clean nullable）。OpenAPI schema 要照這個物件形狀描述（例:`name_tc` 是 `object{String:string, Valid:boolean}`）。
   - **Admin `/jobs`**（`scrapeJobDTO`）用**乾淨 pointer**（`*int32` / `*string`）→ 是 clean nullable（`items_count`/`finished_at`/`error` 可為 `null`）。照 clean 寫。
3. **錯誤回應**一律 `{"error":"message"}`（`errors.go` 的 `errorResponse`）。定義一個共用 `Error` schema。

### 3.2 Endpoint 清單（以 code 為準核對,以下為導引）

**Public（無 auth）**
| Method Path | Query | Response（扁平,照 handler struct）|
|---|---|---|
| `GET /health` | – | `{status:"ok"}` |
| `GET /api/v1/items` | `limit`(1–200,def 50)`cursor`(opaque)`job``minLevel``maxLevel``category``nameContains` | `{items:[{id,name_cn,name_tc(NullString),name_en(NullString),level,job,category}], next_cursor:string\|null, total_returned}` |
| `GET /api/v1/items/{id}` | `world`(def 陸行鳥) | `{item:{…}, latest_market:{world_or_dc,min_price_nq(NullInt32),min_price_hq,current_avg_price(NullString),regular_sale_velocity(NullString),units_for_sale,units_sold,fetched_at}\|null}` |
| `GET /api/v1/items/{id}/history` | `world`(def 陸行鳥)`days`(1–90,def 7) | `{item_id,world_or_dc,days,snapshots:[{min_price_nq,min_price_hq,regular_sale_velocity,fetched_at}], total}` |
| `GET /api/v1/dashboard` | `world`(def 陸行鳥)`limit`(1–200,def 50)`job` | `{world_or_dc,items:[{id,name_tc(NullString),name_cn,level,job,job_name_tc,min_price_nq,min_price_hq,nq_sale_velocity,hq_sale_velocity,revenue_nq,revenue_hq,revenue_max}], total, calculated_at, notes}` |

**Admin（`Authorization: Bearer <ADMIN_TOKEN>`；401 無/錯 token；scrape 失敗 502）**
| Method Path | Response |
|---|---|
| `POST /api/v1/admin/scrape/wiki` | `{job_id,status,items_upserted,duration_seconds}` |
| `POST /api/v1/admin/scrape/prices` | `{job_id,status,items_processed,snapshots_inserted,duration_seconds}` |
| `POST /api/v1/admin/sync/translations` | 照 `admin.go` SyncTranslations 實際欄位（如 `items_updated,missing_tc,missing_en,duration_seconds`）——**讀 code 確認** |
| `GET /api/v1/admin/jobs` | `[scrapeJobDTO]`：`{id,job_type,status,items_count:int\|null,started_at,finished_at:string\|null,error:string\|null}`;確認有無 `limit` query（讀 code）|

> 以上是導引;**逐一以 handler 實際 struct / query 解析為準**,欄位名、型別、預設值、驗證邊界（limit 1–200、days 1–90）都要對上。

### 3.3 OpenAPI 結構建議
- `info`（title、version 對齊專案、description 一句）、`servers`（`https://ff14-marketwatch.onrender.com` + local `http://localhost:8081`）
- `components.securitySchemes`:`bearerAuth`（type http, scheme bearer）;只掛在 admin operations
- `components.schemas`:共用 `Error`、`NullString`（`{String,Valid}`）、`NullInt32`（`{Int32,Valid}`）、`Item`、`LatestMarket`、`Snapshot`、`DashboardItem`、`ScrapeJob` 等,避免重複
- 每個 operation 標 `summary`、`tags`（items / dashboard / admin / health）、正確的 response codes（200 / 400 / 401 / 404 / 502 各 endpoint 對應）

---

## 4. 執行步驟
1. `git checkout main && git pull && git checkout -b feat/m7b-openapi`
2. 精讀 §0 的 handler/errors/main.go,列出「實際」endpoint × 參數 × response 對照（可先貼回報給使用者確認再寫,見開工前回報）
3. 寫 `apps/ff14-marketwatch/openapi.yaml`（先 public、後 admin;用 `$ref` 共用 schema）。commit：`docs(api): add OpenAPI 3 spec for /api/v1`
4. 更新 README API 小節（移除佔位、連 `openapi.yaml`）。commit：`docs(readme): link OpenAPI spec`
5. 驗證（§5）→ push → PR

## 5. Acceptance Criteria
- [ ] `apps/ff14-marketwatch/openapi.yaml` 通過**真的 OpenAPI validator**（如 `npx @redocly/cli lint` 或 `swagger-cli validate` 或等效;**不要**用 PowerShell PSParser 之類冒充）——貼工具與輸出
- [ ] 涵蓋全部 endpoint:`/health` + 5 個 public + 4 個 admin
- [ ] **忠實反映現況**:無 `{data,meta}` 外層;query 層 nullable 為 `{String/Int32,Valid}` 物件、admin `/jobs` 為 clean nullable;錯誤為 `{error}`;admin 掛 bearer auth
- [ ] 參數邊界正確（limit 1–200、days 1–90、world 預設 陸行鳥、cursor opaque）
- [ ] README API 小節已連到 `openapi.yaml`、無殘留「coming in M7b」
- [ ] **未改任何 API 程式碼**;`make build`/`make test` 綠
- [ ] PR description 全文貼回 + §5 結果

## 6. 風險與注意
| 訊號 | 處理 |
|---|---|
| 憑 plan/記憶寫成 `{data,meta}` 或 clean nullable | 以 handler struct 為唯一真實來源;§3.1 三差異逐一核對 |
| 想「順手美化」醜 nullable | **不改 code、不美化 spec**;只如實記錄。可在回報**建議**把「query 層 nullable 序列化正規化成 admin 那種 clean DTO」列入 ROADMAP（工程 tech-debt）——但本 stage 不做 |
| validator 沒裝 | `npx @redocly/cli`（Node 臨時用可）或線上 validator;把方法與結果貼回報 |
| SyncTranslations / jobs 欄位猜錯 | 一定讀 `admin.go` 實際 struct,別猜 |

## 7. 完成後回報
1. PR URL + PR description 全文
2. §5 結果（含 validator 工具與輸出）
3. openapi.yaml 的 endpoint × response 摘要（讓使用者快速核對忠實度）
4. **建議 ROADMAP 追加項**（query 層 nullable 序列化不一致 → 正規化;本 stage 只記錄不改）
5. 任何偏離
