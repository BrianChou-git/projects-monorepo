# M6 Hand-off Brief: 部署到 fly.io（Tokyo nrt）+ Neon Postgres + GitHub Actions CD

> **執行模式**：Claude Code on Windows，Git Bash 環境。
> **完成定義**：ff14-marketwatch 跑在公開網址（`https://ff14-marketwatch.fly.dev`）、資料已灌、push main 會自動 deploy；交付 `feat/m6-deploy` PR + PR description 全文貼回對話。
> **特別性**：M6 牽涉**帳號層級的手動前置**（fly.io / Neon / GitHub secret），這些**執行模型做不了**（需要使用者的憑證與瀏覽器）。本 brief 明確分成「§3 使用者手動」與「§4 模型交付檔案」與「§5 協作首發」三塊。

---

## 0. Claude Code 設定 + 先讀這些

**啟動前確認**：Effort=medium、Sonnet；Context > 70% 強制 `/compact`。

動工前讀：
1. `CLAUDE.md` —「Monorepo Docker / workspace-local module 模式」段（**Dockerfile 用 monorepo-root context + `GOWORK=off`**，這決定 fly.toml 放哪）、部署相關踩坑
2. `docs/FF14_MarketWatch_Plan.md` §11（部署 fly.io 對齊）
3. `apps/ff14-marketwatch/Dockerfile` — **已存在**、multi-stage、EXPOSE 8081、`entrypoint.sh` 跑 goose CLI migration 再起 server
4. `apps/ff14-marketwatch/entrypoint.sh` + `cmd/api/main.go`（`runMigrations` 用 embedded FS）— **migration 會在啟動時自動跑**（entrypoint goose CLI 一次 + main.go embedded 一次，皆 idempotent）
5. `apps/ff14-marketwatch/.env.example` — 完整 env 清單（哪些要當 fly secret、哪些走 fly.toml env）
6. `.github/workflows/ff14-ci.yml` — 既有 lint/test workflow（deploy workflow 要 gate 在它綠燈之後）

---

## 1. 目標

把 **ff14-marketwatch（單一 Go binary：API + web + admin）** 部署到 fly.io 東京（nrt），DB 用 **Neon**（外接 serverless Postgres），並用 **GitHub Actions 做 push-main 自動 deploy**。部署後手動灌一次資料（wiki + translations + prices），拿到可放履歷的 demo URL。

**不含**：M4 排程（價格仍手動觸發）、urlshortener 部署、custom domain、M7 的 ADR/架構圖 polish。

---

## 2. 範圍

### 2.1 In scope（模型交付）

| 路徑 | 內容 |
|---|---|
| `apps/ff14-marketwatch/fly.toml` | app 設定：nrt region、http_service、health check、VM 512mb（**跟 app 放一起**；build context 由 deploy 指令的位置參數控制，不放 root）|
| `apps/ff14-marketwatch/Dockerfile` | 大致沿用；如需對齊 PORT 才微調 EXPOSE（見 §4.2）|
| `.github/workflows/deploy-ff14.yml` | push main（ff14/packages/fly.toml 變動）→ build+test → `flyctl deploy --remote-only` |
| `README.md` | 加「Deployment」小節 + live URL + 灌資料指令（M7 才做完整架構 polish）|
| `apps/ff14-marketwatch/.env.example` | （可選）修掉過時註解：`/api/v1/debug/db/refresh-items` 已移除，改 `/api/v1/admin/sync/translations` |

### 2.2 Out of scope

- ❌ M4 cron / scheduler（價格仍靠手動 `POST /admin/scrape/prices`）
- ❌ 部署 urlshortener（fly.toml 只給 ff14）
- ❌ custom domain（用 `*.fly.dev`）
- ❌ 改 app 業務邏輯 / service / handler
- ❌ 把任何 secret 值 commit 進 repo（DATABASE_URL / ADMIN_TOKEN 只進 `fly secrets`，永不進 git）

---

## 3. 使用者手動前置（一次性，模型做不了，需你的帳號）

> 這段請**使用者本人**在自己機器上做；模型可在旁提供指令但不能代跑（需登入態）。

1. **flyctl**：安裝 + `fly auth login`
2. **建 app**（先不 deploy）：`fly apps create ff14-marketwatch`
3. **Neon**：
   - 建 project，region 選**離 nrt 最近的亞洲節點**（Neon 目前亞洲多為 `ap-southeast-1` 新加坡；若已有東京則更好——依 Neon 當下選單）
   - 取 **DIRECT（非 -pooler）** connection string，並確認結尾帶 `?sslmode=require`
   - ⚠️ **一定要用 direct、不要用 pooler endpoint**：Neon pooler 是 PgBouncer transaction mode，pgx 預設走 extended protocol（隱式 prepared statements）會炸。direct 連線最單純（單一小 app 的連線數綽綽有餘）。詳見 §7。
4. **fly secrets**（值不進 git）：
   ```bash
   fly secrets set \
     DATABASE_URL='postgres://<neon-direct-url>?sslmode=require' \
     ADMIN_TOKEN="$(openssl rand -hex 32)" \
     UNIVERSALIS_USER_AGENT='ff14-marketwatch/1.0 (+https://github.com/BrianChou-git/projects-monorepo)' \
     WIKI_USER_AGENT='Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36'
   ```
   - **ADMIN_TOKEN 用強隨機值**、記下來（灌資料要用）；**絕不用** dev 預設 `dev-admin-token`
   - **WIKI_USER_AGENT 必須瀏覽器風格**（Cloudflare；bot UA 會收到 JS challenge）
   - CSV URL 有 default，可不設；PORT/RPS 走 fly.toml env
5. **GitHub secret**：`fly tokens create deploy` → 把 token 存進 repo Settings → Secrets → Actions，名稱 `FLY_API_TOKEN`

模型在 §4 產完檔後，會請你回報「app 建好了、secrets 設好了、FLY_API_TOKEN 進 GH 了」再進 §5。

---

## 4. 模型交付檔案

### 4.1 `apps/ff14-marketwatch/fly.toml`（跟 app 放一起，不放 root）

fly.toml 的**位置**與 Docker **build context** 是兩回事，可以拆開：
- **context** 由 `fly deploy` 的**位置參數**控制——§5.1 / §4.3 都帶 `.`（從 repo root 跑），context=root，Dockerfile 的 `COPY packages/` 才找得到
- **config 位置**用 `--config apps/ff14-marketwatch/fly.toml` 指定

好處：每個 app 的 fly.toml 跟自己放一起、歸屬一眼可辨，未來加 app 同模式（`apps/<app>/fly.toml` + `.github/workflows/deploy-<app>.yml` 一組），root 不會被多個 `fly.*.toml` 塞爆。

**`[build]` 不寫 `dockerfile`**（改由 CLI `--dockerfile` 帶，避免「相對誰的路徑」歧義）：

```toml
app = "ff14-marketwatch"
primary_region = "nrt"

[env]
  PORT = "8080"
  UNIVERSALIS_RPS = "20"
  UNIVERSALIS_BURST = "5"
  WIKI_RPS = "1"

[http_service]
  internal_port = 8080
  force_https = true
  auto_stop_machines = "stop"
  auto_start_machines = true
  min_machines_running = 0        # 省 free 額度;冷啟動有 ~數秒延遲。M4 上排程後要改 1

  [[http_service.checks]]
    method = "GET"
    path = "/health"
    interval = "15s"
    timeout = "2s"

[[vm]]
  size = "shared-cpu-1x"
  memory = "512mb"                 # 289s prices scrape 要 hold 17k snapshots,256mb 會 OOM
```
> `PORT=8080` 讓 app 綁 8080、`internal_port=8080` 對齊（app 讀 `PORT` env、預設 8081，這裡覆蓋成 8080 走 fly 慣例）。

### 4.2 Dockerfile

現有 Dockerfile 基本可直接用（monorepo-root context、`GOWORK=off`、goose CLI + migrations + entrypoint 都在）。唯一可選微調：`EXPOSE 8081` → `EXPOSE 8080` 對齊（EXPOSE 只是文件性、fly 看 internal_port，不改也能動）。**不要**動 build 邏輯。

### 4.3 `.github/workflows/deploy-ff14.yml`（CD，gate 在 test 之後）

```yaml
name: Deploy ff14-marketwatch
on:
  push:
    branches: [main]
    paths:
      - 'apps/ff14-marketwatch/**'
      - 'packages/**'
      - 'fly.toml'
      - '.github/workflows/deploy-ff14.yml'
concurrency:
  group: deploy-ff14
  cancel-in-progress: false
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: '1.25' }
      - run: cd apps/ff14-marketwatch && GOWORK=off go build ./... && GOWORK=off go test ./...
  deploy:
    needs: test
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: superfly/flyctl-actions/setup-flyctl@master
      - run: >
          flyctl deploy --remote-only
          --config apps/ff14-marketwatch/fly.toml
          --dockerfile apps/ff14-marketwatch/Dockerfile
          .
        env:
          FLY_API_TOKEN: ${{ secrets.FLY_API_TOKEN }}
```
`--remote-only`：fly 遠端 build image，CI 不需要本機 Docker。結尾 `.`：checkout 後 CWD=repo root，故 context=root（Dockerfile 的 `COPY packages/` 要用到）。`--config`/`--dockerfile` 指到 app 目錄的檔。`needs: test` 讓沒過測試就不 deploy（真 CD gated on tests，履歷加分點）。

### 4.4 README「Deployment」小節

簡述：平台（fly.io nrt）+ DB（Neon）+ CD（push main 自動 deploy）+ live URL + 「首次/資料更新」的灌資料指令（§5.2）。完整架構圖 / ADR 留 M7。

---

## 5. 協作首發 + 灌資料

### 5.1 首次部署（先手動驗證，再交給 CD）

> `fly deploy` 需登入態，**使用者跑**（模型不能代）。

1. 使用者在 feature branch 上、**從 repo root** 先手動驗證一次：
   ```bash
   fly deploy --remote-only \
     --config apps/ff14-marketwatch/fly.toml \
     --dockerfile apps/ff14-marketwatch/Dockerfile \
     .
   ```
   確認 **Dockerfile 在 fly 遠端 build 通、migrations 對 Neon 跑過（看 log `migrations applied`）、`/health` 回 200**。
2. 驗證 OK → merge PR 進 main → `deploy-ff14.yml` 接手，之後 push main 自動 deploy。

### 5.2 灌資料（順序重要；prices 那步有 fly edge timeout 陷阱）

DB migrate 後是空的。用 **§3 設定的 ADMIN_TOKEN** 觸發：
```bash
BASE=https://ff14-marketwatch.fly.dev
TOKEN=<你的 ADMIN_TOKEN>

# 1) items（快）
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/scrape/wiki
# 2) 翻譯 name_tc/name_en（快）
curl -X POST -H "Authorization: Bearer $TOKEN" $BASE/api/v1/admin/sync/translations
```
3) **prices（~289 秒，9 個 world）** —— **不要**直接對公開 URL curl：fly edge proxy 很可能在 request 跑完前逾時。改從 **VM 內部**打 localhost 繞過 edge：
```bash
fly ssh console
# 進 VM 後：
apk add --no-cache curl 2>/dev/null; \
curl -X POST -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:8080/api/v1/admin/scrape/prices
```
（VM 內 `$ADMIN_TOKEN` 已是 secret 注入的環境變數。localhost 不經 edge，5 分鐘內跑完沒問題。）

### 5.3 冒煙驗證
瀏覽器開 `https://ff14-marketwatch.fly.dev/`：Dashboard 有 revenue、`/items` 排序/篩選/分頁正常、`/items/{id}` 詳情頁切 world 有 9 個維度資料、SVG 走勢圖顯示。

---

## 6. Acceptance Criteria

### 部署
- [ ] `fly.toml` 在 **`apps/ff14-marketwatch/`**、region=nrt；deploy 用 `--config`/`--dockerfile` + 位置參數 `.`（context=root）
- [ ] `https://ff14-marketwatch.fly.dev/health` 回 200
- [ ] 首頁 `/`、`/items`、`/items/{id}` 皆正常（灌完資料後）
- [ ] Neon 用 **direct 連線 + sslmode=require**；app log 無 prepared-statement / PgBouncer 錯誤

### 資料
- [ ] wiki + translations + prices 都灌過；`/items/{id}` world 選 9 個維度都有資料（含 DC 陸行鳥聚合）

### CD
- [ ] `deploy-ff14.yml` 存在、gate 在 build+test 之後、用 `FLY_API_TOKEN`
- [ ] push 一個 ff14 路徑下的小改動到 main → CI 綠 → 自動 deploy 成功、live URL 更新

### 安全 / 範圍
- [ ] repo 內**無任何 secret 值**（DATABASE_URL / ADMIN_TOKEN 只在 fly secrets / GH secret）
- [ ] ADMIN_TOKEN 是強隨機值，非 dev 預設
- [ ] urlshortener 未被動；README 有 Deployment 小節 + live URL

### PR
- [ ] PR description 全文貼回對話 + §6 結果（含 live URL、`fly logs` 關鍵行、灌資料後的冒煙截圖或 curl）

---

## 7. 風險與陷阱（M6 特有）

| 陷阱 | 處理 |
|---|---|
| **Neon pooler + pgx 炸 prepared statement** | 用 Neon **direct（非 -pooler）**連線字串;真要用 pooler 才需在 DSN 加 `default_query_exec_mode=simple_protocol` 之類。direct 最單純 |
| **prices scrape ~289s 被 fly edge 逾時** | 初次灌 prices 從 `fly ssh console` 打 `http://localhost:8080`繞過 edge（§5.2）|
| **build context 不是 root → `COPY packages/` 失敗** | deploy 一定帶結尾位置參數 `.` 且**從 repo root 執行**,讓 context=root;fly.toml 放 app 目錄沒關係(位置由 `--config` 指、context 由 `.` 控),別漏那個 `.` |
| **WIKI_USER_AGENT 非瀏覽器 → Cloudflare JS challenge** | fly secret 設瀏覽器風格 UA;scrape wiki 若回非 JSON 先查這個 |
| **256mb VM 在 prices scrape OOM** | VM 設 512mb |
| **migration 對 Neon 沒跑** | entrypoint goose + main.go embedded 皆會跑;看 deploy log `migrations applied`;Neon direct + sslmode=require 要對 |
| **scale-to-zero 冷啟動** | `min_machines_running=0` 省額度但首請求慢幾秒;要 demo 隨點隨開改 1;M4 上排程後**必須**改 1 |
| **secret 誤入 git** | fly.toml 只放非敏感 env;DATABASE_URL/ADMIN_TOKEN 一律 `fly secrets set`;PR 前 grep 確認無洩漏 |

---

## 8. 完成後回報
1. **live URL** + `/health` 200 佐證
2. PR URL + PR description 全文
3. §6 acceptance 結果（含灌資料後冒煙證據、一次 CD 自動 deploy 成功的 run 連結）
4. 任何偏離決策
5. 建議回填 CLAUDE.md（fly + Neon direct 連線、289s scrape 走 ssh localhost、monorepo co-located fly.toml + deploy 帶 `--config`/`--dockerfile` 與位置參數 `.` 控 build context 這幾條部署踩坑）
6. M7（ADR + README 架構圖 + 截圖 polish）或 M4（排程）下一步順序確認
