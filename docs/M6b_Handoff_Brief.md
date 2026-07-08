# M6b Hand-off Brief: 部署到 Render（Singapore）free + Neon Postgres

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：ff14-marketwatch 跑在 Render 公開網址、資料已灌、push main（CI 綠）自動 deploy；交付 `feat/m6b-render-deploy` PR + PR description 全文貼回對話。
> **為什麼是 M6b**：M6 原訂 fly.io，但 fly 註冊要預刷信用卡。改用 **Render**（免信用卡、跟既有 urlshortener 同平台），DB 續用 **Neon**（外接）。M6（fly）brief 與 PR #31 **保留當紀錄、不 merge**。
> **平台差異已查證**（2026-07）：見文末 Sources。

---

## 0. Claude Code 設定 + 先讀這些

**啟動前確認**：Effort=medium、Sonnet；Context > 70% 強制 `/compact`。

動工前讀：
1. `CLAUDE.md` —「Monorepo Docker / workspace-local module 模式」段（Dockerfile monorepo-root context + `GOWORK=off`）
2. `docs/M6_Handoff_Brief.md` — fly 版,用來對照哪些沿用（Dockerfile、Neon direct、灌資料順序）、哪些換掉（fly.toml→render.yaml、部署機制）
3. `apps/ff14-marketwatch/Dockerfile` + `entrypoint.sh` + `cmd/api/main.go` — migration 啟動時自動跑、app 綁 `:PORT`
4. `apps/ff14-marketwatch/.env.example` — env 清單

---

## 1. 目標

把 ff14-marketwatch（單一 Go binary：API + web + admin）部署到 **Render 新加坡 free**，DB 用 **Neon**（外接 serverless Postgres，新加坡節點），push main 且 **CI 綠** 就自動 deploy。灌一次資料後拿到 demo URL。

**不含**：M4 排程（見 §7 註記，Render free 休眠會殺掉 in-process cron，M4 之後改 external-trigger）、urlshortener 重部署、custom domain、M7 polish。

---

## 2. 範圍

### 2.1 In scope（模型交付）

| 路徑 | 內容 |
|---|---|
| `render.yaml`（**repo root**，檔名必須就叫這個）| Render Blueprint：定義 ff14 web service（docker / free / singapore / healthCheckPath / dockerContext . / envVars）|
| `README.md` | Deployment 小節改寫成 Render + live URL 佔位 + §5.2 灌資料指令 |
| `apps/ff14-marketwatch/.env.example` | 修過時註解 `/api/v1/debug/db/refresh-items` → `/api/v1/admin/sync/translations`（#31 有做但沒 merge，這裡重做）|

**不動**：Dockerfile（Render 也吃它；`EXPOSE 8081` 在 Render 只是文件性、Render 靠注入的 `PORT` 偵測實際埠，不用改）。**不建**任何 GitHub Actions deploy workflow（Render 原生 Git 部署，見 §3/§4.1）。

### 2.2 Out of scope

- ❌ M4 cron（价格仍手動；Render free 休眠使 in-process cron 失效，M4 另議）
- ❌ GitHub Actions deploy workflow / `FLY_API_TOKEN`（Render 原生部署,不需要）
- ❌ 動 app 業務邏輯 / service / handler / urlshortener
- ❌ 任何 secret 值進 git（DATABASE_URL / ADMIN_TOKEN 用 `sync: false`，在 Render dashboard 填）

---

## 3. 使用者手動前置（一次性，需你的帳號）

1. **Neon**：建 project，region 選**新加坡**（`ap-southeast-1`，跟 Render singapore 同區低延遲）；取 **DIRECT（非 -pooler）** 連線字串，結尾加 `?sslmode=require`（pooler + pgx 會炸 prepared statement，見 §7）
2. **Render**（免信用卡）：`New → Blueprint` → 連 GitHub repo `projects-monorepo` → Render 讀 root 的 `render.yaml` 建立 service
3. **在 Render dashboard 填 `sync: false` 的 secrets**：
   - `DATABASE_URL` = Neon direct URL（含 `?sslmode=require`）
   - `ADMIN_TOKEN` = 強隨機（`openssl rand -hex 32`），記下來灌資料用；**不要**用 dev 預設
   - `WIKI_USER_AGENT` = 瀏覽器風格（Cloudflare；bot UA 會收 JS challenge）
   - `UNIVERSALIS_USER_AGENT` = 識別性 UA
4. **確認 `ff14-ci` 在 push main 會跑並回報 check**（已確認：`ff14-ci.yml` on push branches [main]）——`autoDeployTrigger: checksPass` 靠它 gate

> 模型產完 §4 檔後,你做 2–3 才會真的建立 service。

---

## 4. 模型交付

### 4.1 `render.yaml`（repo root）

```yaml
services:
  - type: web
    name: ff14-marketwatch
    runtime: docker
    plan: free
    region: singapore
    dockerfilePath: apps/ff14-marketwatch/Dockerfile
    dockerContext: .                 # ← build context = repo root，Dockerfile 的 COPY packages/ 才找得到
    healthCheckPath: /health
    autoDeployTrigger: checksPass     # 只在 CI(ff14-ci) 綠燈才 deploy;若此值/CI check 沒接上,退回 commit(每次 push 都 deploy)
    envVars:
      - key: PORT
        value: "10000"               # Render 慣例埠;app 讀 PORT env 綁 :10000
      - key: UNIVERSALIS_RPS
        value: "20"
      - key: UNIVERSALIS_BURST
        value: "5"
      - key: WIKI_RPS
        value: "1"
      - key: DATABASE_URL
        sync: false                  # Neon direct + sslmode=require,dashboard 填
      - key: ADMIN_TOKEN
        sync: false
      - key: WIKI_USER_AGENT
        sync: false
      - key: UNIVERSALIS_USER_AGENT
        sync: false
```

要點：
- `dockerContext: .`（相對 repo root，因未設 `rootDir`）+ `dockerfilePath: apps/ff14-marketwatch/Dockerfile` = root context + app Dockerfile。**這是 monorepo 的關鍵**，漏了 `COPY packages/httpclient` 會失敗。
- **secrets 一律 `sync: false`**：Docker service 的 envVars 會同時變成 build arg + runtime env；給明值等於進 git，所以敏感值用 `sync: false`、留白在 dashboard 填。build 不需要任何 secret（migration 在 runtime 由 entrypoint 跑），所以 `sync: false` 不影響 build。
- `autoDeployTrigger`：確認 Render 現行文件的確切列舉值（`checksPass` / `commit` / `off`）；接不上 CI check 就用 `commit`。
- **執行模型請先用 Render 文件核對本檔每個欄位名**（別照抄，版本可能微調）。

### 4.2 README「Deployment」小節

平台 Render（singapore, free）+ DB Neon + push main（CI 綠）自動 deploy + live URL 佔位 + §5.2 灌資料指令。註明 free 15 分休眠 → 首次訪問冷啟動數十秒屬正常。完整架構圖 / ADR 留 M7。

### 4.3 `.env.example`
把過時 `/api/v1/debug/db/refresh-items` 註解改成 `/api/v1/admin/sync/translations`。

---

## 5. 協作首發 + 灌資料

### 5.1 首發
Blueprint 連好 + secrets 填好後,Render 會自動首 deploy（build Dockerfile → entrypoint 跑 goose migration 對 Neon → 起 server）。看 Render 的 deploy log：**`migrations applied`、`/health` 綠**。

### 5.2 灌資料（重點：prices 289 秒,別靠平台）

wiki + translations 快,可對公開 URL curl：
```bash
BASE=https://<你的-render-service>.onrender.com
TOKEN=<ADMIN_TOKEN>
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/scrape/wiki
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/sync/translations
```

**prices（~289 秒,9 個 world）**：Render free **不一定有 Shell**、公開 URL 打這麼久也可能被平台逾時。最保險——**在本機對同一個 Neon DB 灌**（誰寫 Neon,部署端就讀得到）：
```bash
# 本機 .env 的 DATABASE_URL 指向同一個 Neon direct URL,起 app:
make dev-up        # 或 go run ./cmd/api(DATABASE_URL=neon)
curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8081/api/v1/admin/scrape/prices
```
localhost 不經任何平台 proxy,289 秒跑得完;寫進 Neon 後,Render 上的服務讀同一份資料。

### 5.3 冒煙驗證
`https://<service>.onrender.com/`：Dashboard 有 revenue、`/items` 排序/篩選/分頁正常、`/items/{id}` 詳情頁切 world 有 9 維資料、SVG 走勢圖顯示。(首次訪問可能冷啟動等數十秒。)

---

## 6. Acceptance Criteria

### 部署
- [ ] `render.yaml` 在 **repo root**、`runtime: docker`、`plan: free`、`region: singapore`、`dockerContext: .`、`dockerfilePath: apps/ff14-marketwatch/Dockerfile`、`healthCheckPath: /health`
- [ ] 每個 render.yaml 欄位名都對照過 Render 現行文件（非照抄本 brief）
- [ ] Render 首 deploy 成功、log 有 `migrations applied`、`/health` 綠
- [ ] Neon 用 **direct + sslmode=require**;app log 無 prepared-statement / PgBouncer 錯誤

### 資料 / CD
- [ ] wiki + translations + prices 都灌過;`/items/{id}` world 選 9 維都有資料（含 DC 陸行鳥聚合）
- [ ] push 一個 ff14 路徑小改到 main → `ff14-ci` 綠 → Render 自動 deploy（`autoDeployTrigger: checksPass` 生效;若退回 `commit` 要在 PR 註明原因）

### 安全 / 範圍
- [ ] repo 內**無任何 secret 值**（grep render.yaml / README 確認;敏感值都 `sync: false`）
- [ ] ADMIN_TOKEN 強隨機、非 dev 預設
- [ ] 未動 urlshortener / app 業務邏輯;README 有 Render Deployment 小節 + live URL

### PR
- [ ] PR description 全文貼回對話 + §6 結果（live URL、Render deploy log 關鍵行、灌資料後冒煙 curl/截圖）

---

## 7. 風險與陷阱（Render 特有）

| 陷阱 | 處理 |
|---|---|
| **free 15 分休眠 → in-process cron 失效** | M4 **不要**用內建 cron;改 external-trigger（cron-job.org / GH Actions schedule）打 admin endpoint + scrape 改非同步。**本站(M6b)不做,只註記** |
| **Neon pooler + pgx 炸 prepared statement** | 用 Neon **direct（非 -pooler）** + `?sslmode=require` |
| **prices 289s 被平台逾時 / free 無 Shell** | 灌 prices 在**本機對同一個 Neon** 跑（§5.2）;wiki/translations 快,可走公開 URL |
| **render.yaml 檔名/位置錯** | 必須是 repo **root** 的 `render.yaml`（就叫這名）|
| **dockerContext 沒設成 root** | `dockerContext: .`;漏了 `COPY packages/` 會 build 失敗 |
| **secret 誤入 git** | 敏感 env 一律 `sync: false`,值在 dashboard 填;PR 前 grep render.yaml/README 無洩漏 |
| **autoDeployTrigger 列舉值/欄位名版本差異** | 執行模型以 Render 現行文件為準核對;checksPass 接不上就 commit |
| **free demo 冷啟動** | 首訪等數十秒屬正常;要隨點隨開需付費 instance(不在本站範圍) |

---

## 8. 完成後回報
1. **live URL**（`*.onrender.com`）+ `/health` 200 佐證
2. PR URL + PR description 全文
3. §6 acceptance 結果（含 Render deploy log、灌資料冒煙證據、一次 CI-gated 自動 deploy 成功佐證）
4. 任何偏離決策（尤其 render.yaml 欄位若跟本 brief 不同、為何）
5. 建議回填 CLAUDE.md（Render Blueprint monorepo `dockerContext: .`、`sync: false` secrets、`autoDeployTrigger: checksPass` gate、Neon direct、289s 灌資料走本機這幾條）
6. M4（改 external-trigger 非同步 scrape）或 M7（polish）下一步順序確認

---

## Sources（平台事實查證，2026-07）
- Render Blueprint spec：https://render.com/docs/blueprint-spec
- Render Monorepo（dockerfilePath / dockerContext）：https://render.com/docs/monorepo-support
- Render Docker：https://render.com/docs/docker
- Render Free（15 分休眠）：https://render.com/docs/free
- Render Deploys（autoDeployTrigger / checksPass）：https://render.com/docs/deploys
