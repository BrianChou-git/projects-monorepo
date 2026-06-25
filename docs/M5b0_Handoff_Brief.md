# M5b.0 Hand-off Brief: 後端 per-world 價格抓取（為 M5b 詳情頁 world 選擇器鋪路）

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：交付一支 `feat/m5b0-per-world-prices` PR，CI 全綠、§5 驗收條件全部 ✓ + PR description 全文貼回對話。
> **為什麼有這個 stage**：M5b 詳情頁要讓使用者指定 world，但目前 `ScrapePrices` 只用固定 `targetWorld="陸行鳥"`（DC 聚合）寫 snapshot，DB 內**沒有任何單一 world 的價格資料**。先補這層後端，M5b 的 world 選擇器才有資料可顯示。本 stage 純後端、不碰前端、不碰 HTTP API contract。

---

## 0. Claude Code 設定 + 先讀這些

**啟動前確認（CLAUDE.md / handoff §7.4）**：
- **Effort=medium、Model 顯式選 Sonnet（非 auto）** —— Effort=high 會隱性升 1M context 炸 credit
- **Context > 70% 強制 `/compact`**（每 commit 後檢查，不是建議）
- 本 brief 刻意短（~200 行）；吸取 M3c 500+ 行教訓

動工前讀：
1. `CLAUDE.md` —「Go 開發踩坑備忘」全段（特別 Docker `GOWORK=off` → `go mod tidy`、defer `context.Background()`）
2. `apps/ff14-marketwatch/internal/service/scraper.go` — `ScrapePrices` 與 `ScraperService` 結構（本 stage 主戰場）
3. `apps/ff14-marketwatch/internal/universalis/world.go` — `DataCenterChocobo` + `ChocoboWorlds`（8 個 world 清單，single source of truth）
4. `apps/ff14-marketwatch/internal/universalis/client.go` — `FetchMulti`（已自動 batch 100 IDs/req，吃任意 world-or-DC 字串）
5. `apps/ff14-marketwatch/cmd/api/main.go` 第 ~91 行 — `NewScraperService(..., universalis.DataCenterChocobo)` wiring

---

## 1. 目標

讓 `ScrapePrices` 對 **DC「陸行鳥」聚合 + 8 個 ChocoboWorlds**（共 9 個維度）各抓一份當前市場資料、各寫一筆 snapshot。完成後 `latest_market` view 會對每個 item 同時有 `world_or_dc="陸行鳥"`（聚合）與 `world_or_dc="伊弗利特"` …等 8 個 world 的最新值。

**關鍵限制：DC 聚合那筆「陸行鳥」必須保留**，因為 M5a 的 Dashboard handler 寫死 `World: "陸行鳥"`（`internal/web/handlers.go`）；拿掉 DC 聚合 = Dashboard 變空。所以本 stage 是**新增 8 個 world 維度，不是取代** DC。

---

## 2. 範圍

### 2.1 In scope

| 路徑 | 改動 |
|---|---|
| `internal/service/scraper.go` | `ScraperService.targetWorld string` → `targetWorlds []string`；`ScrapePrices` 外層加 world 迴圈；`PriceScrapeResult` 加 per-world 計數 |
| `cmd/api/main.go` | `NewScraperService(...)` 傳入 `append([]string{universalis.DataCenterChocobo}, universalis.ChocoboWorlds...)` |
| `internal/service/scraper_unit_test.go` | 更新 `TestNewScraperService`（欄位改名）|
| `internal/service/scraper_test.go` | 更新／新增 integration 或 fake-based test：assert 每個 world 都有 snapshot |

### 2.2 Out of scope（不要做）

- ❌ 動 `/api/v1/*` HTTP API contract（JSON handler 不改；M5b 前端才碰 world 參數）
- ❌ 改 DB schema（`market_snapshots.world_or_dc` 是 TEXT、`latest_market` view 已 `DISTINCT ON (item_id, world_or_dc)`，天然支援 per-world，**不需要 migration**）
- ❌ 動 Dashboard / `internal/web/*`（M5b 才碰前端）
- ❌ 排程（M4 才做 cron；本 stage 維持手動 `POST /api/v1/admin/scrape/prices` 觸發）
- ❌ 動 urlshortener
- ❌ 平行抓 9 個 world（見 §3.3：先序列，避免一次打爆 Universalis）

---

## 3. 設計細節

### 3.1 結構改動

```go
// scraper.go
type ScraperService struct {
    // ...既有欄位...
    targetWorlds []string   // [0]=DC 聚合「陸行鳥」, [1..]=ChocoboWorlds
}

func NewScraperService(..., targetWorlds []string) *ScraperService {
    return &ScraperService{ /* ... */ targetWorlds: targetWorlds }
}
```

`main.go`：
```go
worlds := append([]string{universalis.DataCenterChocobo}, universalis.ChocoboWorlds...)
scraperSvc := service.NewScraperService(queries, wc, uc, tf,
    cfg.TranslationTCCSVURL, cfg.TranslationENCSVURL, worlds)
```

### 3.2 ScrapePrices 迴圈

外層對 `s.targetWorlds` 迭代，內層維持既有「FetchMulti → for resp → InsertMarketSnapshot」邏輯，差別只在 `WorldOrDc: world`（不再是固定 `s.targetWorld`）：

```go
items, err := s.q.ListAllItems(ctx)         // 抓一次 item 清單即可
itemIDs := /* ... */
for _, world := range s.targetWorlds {
    results, err := s.uniClient.FetchMulti(ctx, world, itemIDs)
    if err != nil {
        finalStatus, finalErrMsg = "failed", err.Error()
        return nil, fmt.Errorf("universalis fetch world=%s: %w", world, err)
    }
    for itemID, resp := range results {
        // ...既有 InsertMarketSnapshot，WorldOrDc: world...
        inserted++
    }
}
```

**錯誤策略**：任一 world fetch 失敗就整個 job 標 `failed` 並 return（維持既有 all-or-nothing 行為，最簡單、可預測）。若想更韌性（單一 world 失敗不影響其他），列為 future follow-up，本 stage 不做。

### 3.3 速率與時間預估

~1960 items ÷ 100 = ~20 batches/world × 9 worlds ≈ **180 requests/scrape**。`FetchMulti` 走 `rate.Limiter`（config `UNIVERSALIS_RPS=20`）→ 約 9~12 秒。Admin handler 已用 per-handler `context.WithTimeout(2*time.Minute)`（M3c），9 個 world 序列跑綽綽有餘。**序列跑即可，不要 errgroup 平行 9 個 world**（會瞬間爆 RPS、也讓錯誤歸因變難）。

### 3.4 PriceScrapeResult 計數

`SnapshotsInserted` 現在會 ≈ items × 9。建議加欄位讓 job 紀錄更清楚（可選但推薦）：
```go
type PriceScrapeResult struct {
    JobID             int64
    WorldsScraped     int   // = len(targetWorlds)
    ItemsProcessed    int   // = len(items)（單一 world 的 item 數）
    SnapshotsInserted int   // 跨所有 world 總和
    Duration          time.Duration
}
```
`scrape_jobs.items_count` 維持寫 `inserted`（總 snapshot 數）即可，語意改變在 PR description 註明。

---

## 4. 執行步驟

### Step 1 — branch + 結構改名
```bash
git checkout main && git pull
git checkout -b feat/m5b0-per-world-prices
```
改 `ScraperService.targetWorld` → `targetWorlds []string`、`NewScraperService` 簽章、`main.go` wiring、`scraper_unit_test.go` 的 `TestNewScraperService`。
`cd apps/ff14-marketwatch && go build ./...` 確認編譯過。
commit：`refactor(service): scraper targetWorld -> targetWorlds list`

### Step 2 — ScrapePrices world 迴圈
照 §3.2 改 `ScrapePrices`。
commit：`feat(service): scrape prices per-world across Chocobo DC and worlds`

### Step 3 — 測試
更新／新增 `scraper_test.go`：fake `PriceFetcher` 記錄每次 `FetchMulti` 收到的 `worldOrDC`，assert 9 個維度都被呼叫、每個 world 都 InsertMarketSnapshot。沿用既有 fake pattern（見現有 `scraper_test.go`）。
```bash
cd apps/ff14-marketwatch && go test ./internal/service/...
```
commit：`test(service): assert per-world price snapshots`

### Step 4 — go mod + lint + 本機 re-scrape 驗證
```bash
cd apps/ff14-marketwatch && go mod tidy   # GOWORK=off Docker 需要
make build && make test && make lint
make dev-up && sleep 5
curl -X POST -H "Authorization: Bearer dev-admin-token" http://localhost:8081/api/v1/admin/scrape/prices
# 確認回傳 snapshot 數 ≈ items×9
docker exec monorepo-postgres psql -U postgres -d ff14 -c \
  "SELECT world_or_dc, count(*) FROM latest_market GROUP BY world_or_dc ORDER BY 1;"
# 期望看到 陸行鳥 + 8 個 world 各一列
```
> ⚠️ DB 名稱／psql 連線字串以實際 docker-compose 設定為準（若非 `ff14` 自行調整）。

### Step 5 — push + PR
```bash
git push -u origin HEAD
gh pr create --fill --base main --title "feat: M5b.0 per-world price scraping"
```
PR description 含 §5 全勾 + 上面 psql 9-列輸出貼證據。**不要自己 merge。**

---

## 5. Acceptance Criteria

- [ ] `ScraperService` 用 `targetWorlds []string`、`main.go` 傳 DC + 8 worlds
- [ ] `ScrapePrices` 對 9 個維度各抓各寫，DC「陸行鳥」聚合**仍保留**
- [ ] `go build` / `make test` / `make lint` 全綠
- [ ] 新測試 assert per-world snapshot（fake 記錄 9 個 worldOrDC）
- [ ] `cd apps/ff14-marketwatch && go mod tidy` 後 `go.sum` 無遺漏（Docker/CI 不炸）
- [ ] 本機 re-scrape 後 `latest_market` 對每個 item 有 陸行鳥 + 8 world（貼 psql group-by 輸出）
- [ ] `GET /api/v1/dashboard`（World=陸行鳥）仍正常（DC 聚合沒被破壞）
- [ ] PR description 全文貼回對話

---

## 6. 風險與升級時機

| 訊號 | 處理 |
|---|---|
| Universalis 對某 world 回 5xx / 空 | 既有 `httpclient` 指數退避；持續失敗 → 整 job failed（§3.2 策略）回報 |
| re-scrape 後某 world 完全沒資料 | 可能該 world 該物品無掛單（正常）；只要 DC 聚合 + 多數 world 有資料即算過 |
| Docker build 失敗 | CLAUDE.md 踩坑第 2 項：`go mod tidy` 後再 push |
| Context > 70% | commit → `/compact` → 繼續 |

## 7. 完成後請回報
1. PR URL ＋ 2. PR description 全文 ＋ 3. §5 結果（含 psql 9-列證據）＋ 4. 任何偏離決策 ＋ 5. 建議回填 CLAUDE.md 的踩坑
