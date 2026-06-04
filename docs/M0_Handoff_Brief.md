# M0 Hand-off Brief: 建立 projects-monorepo 並搬入 urlshortener

> 這份文件是給「執行 M0 階段」的工程師 / AI 模型看的具體任務書。
> 配合 `FF14_MarketWatch_Plan.md` 一起讀（那份是策略 spec，這份是戰術 execution）。
> 完成 M0 後，呼叫者會接著推進 M1（Universalis client）。

---

## 0. 你的身份與環境

- 你是一位 Go 後端工程師，要把使用者既有的 `urlshortener` 專案搬進新的 monorepo，並建立 `ff14-marketwatch` 的骨架
- 使用者：`BrianChou-git`（GitHub 帳號）
- 你需要可以讀寫使用者本機資料夾：`D:\ForCoding\`
- 你**不需要**寫業務邏輯，只需要建好結構、改 import 路徑、確保所有東西能 build 與通過既有測試

### 0.1 已知資源

| 路徑 | 內容 |
|---|---|
| `D:\ForCoding\GoProject\src\urlshortener\` | 既有 urlshortener repo（含 `.git`） |
| `D:\ForCoding\GoProject\src\PlayGround\` | 與本任務無關，請勿動 |
| `FF14_MarketWatch_Plan.md` | 策略 spec（你應該讀過再開始） |

### 0.2 目標 Module Path

- Monorepo repo：`github.com/BrianChou-git/projects-monorepo`
- urlshortener 新 import path：`github.com/BrianChou-git/projects-monorepo/apps/urlshortener`
- 共用 packages 新 import path：`github.com/BrianChou-git/projects-monorepo/packages/<name>`

---

## 1. 使用者已拍板的設計決策（不要重新討論）

1. **Monorepo 工具**：Go workspaces（`go.work`），不是 single-module、不是 Bazel
2. **DB 策略**：urlshortener 與 ff14-marketwatch 共用同一個 PostgreSQL **instance**，但各自獨立 **database**（`urlshortener` 與 `ff14_marketwatch`）
3. **Git history**：urlshortener 搬移**不保留** history，直接 copy 檔案。舊的 `D:\ForCoding\GoProject\src\urlshortener\` **保留不動**作為備份
4. **共用 packages**：M0 只建立資料夾結構與 `go.mod` 骨架，**不寫實作**。實作等 M1~M3 需要時再補
5. **技術棧對齊**：ff14-marketwatch 沿用 urlshortener 同樣的工具
   - HTTP router: `chi/v5`
   - DB driver: `pgx/v5`
   - Config: `kelseyhightower/envconfig` + `godotenv`
   - Migrations: `pressly/goose/v3`
   - DB code gen: `sqlc` (postgresql engine)
   - Logging: 標準庫 `log/slog`
   - Linting: `golangci-lint`
   - Go version: `1.25` 起跳

---

## 2. 最終目標結構（M0 完成後應該長這樣）

```
D:\ForCoding\GoProject\src\projects-monorepo\
├── go.work
├── go.work.sum
├── Makefile
├── docker-compose.yml
├── README.md
├── .gitignore
├── .editorconfig                 (optional)
├── .github/
│   └── workflows/
│       ├── urlshortener-ci.yml
│       └── ff14-ci.yml
│
├── apps/
│   ├── urlshortener/             ← 從舊位置 copy 進來，import path 更新
│   │   ├── go.mod                (module: .../apps/urlshortener)
│   │   ├── go.sum
│   │   ├── cmd/api/main.go
│   │   ├── internal/...
│   │   ├── integration/
│   │   ├── Dockerfile            (paths 仍以 app 為根目錄)
│   │   ├── entrypoint.sh
│   │   ├── sqlc.yaml
│   │   ├── .golangci.yml
│   │   ├── .env.example
│   │   └── render.yaml           (留著但暫不動)
│   │
│   └── ff14-marketwatch/
│       ├── go.mod                (module: .../apps/ff14-marketwatch)
│       ├── cmd/
│       │   └── api/
│       │       └── main.go       (最小可跑的 HTTP server: GET /health 回 200)
│       ├── internal/
│       │   ├── config/
│       │   │   └── config.go     (空 stub)
│       │   └── db/
│       │       └── migrations/
│       │           └── .gitkeep
│       ├── Dockerfile            (與 urlshortener 結構鏡像)
│       ├── entrypoint.sh
│       ├── sqlc.yaml
│       ├── .golangci.yml         (與 urlshortener 一致)
│       └── .env.example
│
├── packages/
│   ├── httpclient/
│   │   ├── go.mod
│   │   └── doc.go                (空 stub，只有 package 宣告與 // TODO 註解)
│   ├── logger/
│   │   ├── go.mod
│   │   └── doc.go
│   ├── config/
│   │   ├── go.mod
│   │   └── doc.go
│   └── database/
│       ├── go.mod
│       └── doc.go
│
└── docs/
    ├── FF14_MarketWatch_Plan.md  (從 outputs/ copy 進來)
    └── M0_Handoff_Brief.md       (這份文件)
```

---

## 3. 執行步驟

### Step 1: 建立 monorepo 根目錄

```bash
mkdir -p D:\ForCoding\GoProject\src\projects-monorepo
cd D:\ForCoding\GoProject\src\projects-monorepo
git init
```

建立 root `.gitignore`：

```gitignore
# Go
*.exe
*.test
*.out
*.log
vendor/

# Env
.env
*.env.local

# IDE
.idea/
.vscode/
*.swp

# OS
.DS_Store
Thumbs.db

# Docker
postgres-data/
```

### Step 2: 把 urlshortener 複製進新位置

```bash
mkdir -p D:\ForCoding\GoProject\src\projects-monorepo\apps
xcopy /E /I /H /Y "D:\ForCoding\GoProject\src\urlshortener" "D:\ForCoding\GoProject\src\projects-monorepo\apps\urlshortener"
```

複製後**刪除新位置的 `.git/` 與 `.env`**（保留 `.env.example`）：
```bash
rm -rf D:\ForCoding\GoProject\src\projects-monorepo\apps\urlshortener\.git
rm -f  D:\ForCoding\GoProject\src\projects-monorepo\apps\urlshortener\.env
```

舊位置 `D:\ForCoding\GoProject\src\urlshortener\` 不要動，當作備份。

### Step 3: 改 urlshortener 的 module path

編輯 `apps/urlshortener/go.mod` 第一行：

```diff
- module github.com/BrianChou-git/urlshortener
+ module github.com/BrianChou-git/projects-monorepo/apps/urlshortener
```

全域取代所有 import 路徑（在 `apps/urlshortener/` 目錄下）：

```
github.com/BrianChou-git/urlshortener
→ github.com/BrianChou-git/projects-monorepo/apps/urlshortener
```

確認改到的檔案至少包含：
- `cmd/api/main.go`（已知有 5 個 import）
- `internal/handler/*.go`
- `internal/service/*.go`
- `internal/db/*.go`
- `internal/middleware/*.go`
- `integration/*.go`

驗證：
```bash
cd D:\ForCoding\GoProject\src\projects-monorepo\apps\urlshortener
grep -r "BrianChou-git/urlshortener" .   # 應該完全沒有結果
go build ./...                            # 應該成功
go test ./...                             # 應該全綠
```

### Step 4: 建立 4 個共用 packages 的骨架

對 `httpclient` / `logger` / `config` / `database` 各做一次：

`packages/httpclient/go.mod`：
```
module github.com/BrianChou-git/projects-monorepo/packages/httpclient

go 1.25
```

`packages/httpclient/doc.go`：
```go
// Package httpclient provides a shared HTTP client with retry, timeout, and
// rate-limit primitives, intended for use across all apps in the monorepo.
//
// TODO(M1): implement retrying http.Client wrapper with golang.org/x/time/rate.
package httpclient
```

其他三個比照辦理，描述換成：
- `logger`: `Package logger provides slog-based structured logging conventions shared across apps.`
- `config`: `Package config provides envconfig + godotenv loading helpers shared across apps.`
- `database`: `Package database provides pgxpool factory and migration runner helpers shared across apps.`

### Step 5: 建立 `ff14-marketwatch` 骨架

`apps/ff14-marketwatch/go.mod`：
```
module github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch

go 1.25
```

`apps/ff14-marketwatch/cmd/api/main.go`（最小可跑的 server，M1 會擴充）：
```go
package main

import (
	"log/slog"
	"net/http"
	"os"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	addr := ":" + getenv("PORT", "8081")
	slog.Info("starting ff14-marketwatch", "addr", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
```

`apps/ff14-marketwatch/internal/config/config.go`（空 stub）：
```go
package config

// TODO(M1): mirror urlshortener's envconfig pattern.
// Expected env vars: PORT, DATABASE_URL, UNIVERSALIS_USER_AGENT, ADMIN_TOKEN.
type Config struct{}
```

`apps/ff14-marketwatch/internal/db/migrations/.gitkeep`：空檔案。

`apps/ff14-marketwatch/Dockerfile`（複製 urlshortener 的、調整 binary 名）：
```dockerfile
FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum* ./
RUN go mod download || true
COPY . .
RUN go build -o server ./cmd/api/
RUN go install github.com/pressly/goose/v3/cmd/goose@latest

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /go/bin/goose .
COPY --from=builder /app/internal/db/migrations ./migrations
COPY entrypoint.sh .
RUN chmod +x entrypoint.sh
EXPOSE 8081
CMD ["./entrypoint.sh"]
```

`apps/ff14-marketwatch/entrypoint.sh`：
```sh
#!/bin/sh
set -e
echo "Running migrations..."
./goose -dir ./migrations postgres "$DATABASE_URL" up || echo "(no migrations yet)"
echo "Starting server..."
exec ./server
```

`apps/ff14-marketwatch/.env.example`：
```
PORT=8081
DATABASE_URL=postgres://postgres:postgres@localhost:5432/ff14_marketwatch?sslmode=disable
UNIVERSALIS_USER_AGENT=ff14-marketwatch/0.1 (+https://github.com/BrianChou-git/projects-monorepo)
ADMIN_TOKEN=change-me-in-prod
```

`apps/ff14-marketwatch/sqlc.yaml`（鏡像 urlshortener）：
```yaml
version: "2"
sql:
  - engine: "postgresql"
    queries: "internal/db/query/"
    schema: "internal/db/migrations/"
    gen:
      go:
        package: "db"
        out: "internal/db"
```

`apps/ff14-marketwatch/.golangci.yml`：**直接 copy** urlshortener 同名檔案，不要修改。

### Step 6: 建立 `go.work`

`D:\ForCoding\GoProject\src\projects-monorepo\go.work`：
```go
go 1.25

use (
	./apps/urlshortener
	./apps/ff14-marketwatch
	./packages/httpclient
	./packages/logger
	./packages/config
	./packages/database
)
```

驗證：
```bash
cd D:\ForCoding\GoProject\src\projects-monorepo
go work sync
go build ./apps/urlshortener/...
go build ./apps/ff14-marketwatch/...
```

### Step 7: 建立 `docker-compose.yml`

```yaml
services:
  postgres:
    image: postgres:16-alpine
    container_name: monorepo-postgres
    environment:
      POSTGRES_USER: postgres
      POSTGRES_PASSWORD: postgres
      POSTGRES_MULTIPLE_DATABASES: urlshortener,ff14_marketwatch
    ports:
      - "5432:5432"
    volumes:
      - postgres-data:/var/lib/postgresql/data
      - ./deployments/postgres-init:/docker-entrypoint-initdb.d
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres"]
      interval: 5s
      timeout: 5s
      retries: 10

  urlshortener:
    build:
      context: ./apps/urlshortener
      dockerfile: Dockerfile
    container_name: urlshortener
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      PORT: 8080
      DATABASE_URL: postgres://postgres:postgres@postgres:5432/urlshortener?sslmode=disable
      BASE_URL: http://localhost:8080
      ALLOWED_ORIGINS: http://localhost:3000
    ports:
      - "8080:8080"

  ff14-marketwatch:
    build:
      context: ./apps/ff14-marketwatch
      dockerfile: Dockerfile
    container_name: ff14-marketwatch
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      PORT: 8081
      DATABASE_URL: postgres://postgres:postgres@postgres:5432/ff14_marketwatch?sslmode=disable
      UNIVERSALIS_USER_AGENT: "ff14-marketwatch/0.1 (+https://github.com/BrianChou-git/projects-monorepo)"
      ADMIN_TOKEN: dev-admin-token
    ports:
      - "8081:8081"

volumes:
  postgres-data:
```

由於官方 `postgres` image 不支援多 database，建立 init script `deployments/postgres-init/init-multi-db.sh`：
```sh
#!/bin/bash
set -e
for db in urlshortener ff14_marketwatch; do
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" <<-EOSQL
    SELECT 'CREATE DATABASE $db' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = '$db')\gexec
EOSQL
done
```
記得 `chmod +x` 該檔案。

### Step 8: 建立 root `Makefile`

```makefile
.PHONY: help dev-up dev-down dev-logs build test lint sync clean

help:
	@echo "Targets:"
	@echo "  dev-up      啟動 docker-compose（postgres + 兩個 app）"
	@echo "  dev-down    停掉 docker-compose"
	@echo "  dev-logs    跟 docker-compose log"
	@echo "  build       go build 所有 apps"
	@echo "  test        go test 所有 modules"
	@echo "  lint        golangci-lint 所有 modules"
	@echo "  sync        go work sync"
	@echo "  clean       清掉 build artefacts"

dev-up:
	docker compose up -d --build

dev-down:
	docker compose down

dev-logs:
	docker compose logs -f

build:
	go build ./apps/urlshortener/...
	go build ./apps/ff14-marketwatch/...

test:
	cd apps/urlshortener && go test ./...
	cd apps/ff14-marketwatch && go test ./...

lint:
	cd apps/urlshortener && golangci-lint run --timeout=5m
	cd apps/ff14-marketwatch && golangci-lint run --timeout=5m

sync:
	go work sync

clean:
	rm -f apps/urlshortener/server apps/ff14-marketwatch/server
```

### Step 9: 拆分 CI workflow

把舊的 `apps/urlshortener/.github/workflows/ci.yml` 移到 monorepo root：
```bash
mv apps/urlshortener/.github/workflows/ci.yml .github/workflows/urlshortener-ci.yml
rm -rf apps/urlshortener/.github
```

修改 `urlshortener-ci.yml`：
- 加上 `paths` filter，只在 urlshortener 或共用 packages 變動時跑：
  ```yaml
  on:
    push:
      branches: [ main ]
      paths:
        - 'apps/urlshortener/**'
        - 'packages/**'
        - '.github/workflows/urlshortener-ci.yml'
    pull_request:
      paths:
        - 'apps/urlshortener/**'
        - 'packages/**'
  ```
- 所有 `working-directory` 改為 `apps/urlshortener`
- `goose -dir` 改為 `apps/urlshortener/internal/db/migrations`

複製一份為 `ff14-ci.yml`，調整：
- paths 改 `apps/ff14-marketwatch/**`
- working-directory 改 `apps/ff14-marketwatch`
- database 改 `ff14_marketwatch_test`
- M0 階段 ff14 沒有 integration test 與 migration，把那兩個 step 暫時 comment 掉（加 TODO 註解，M2 啟用）

### Step 10: 建立 root `README.md`

最少要包含：
- 專案簡介（2~3 句）
- 結構樹（從第 2 節貼過來簡化版）
- 快速開始：
  ```
  make dev-up
  curl http://localhost:8080/health
  curl http://localhost:8081/health
  make dev-down
  ```
- 各 app 連結到自己的 README（urlshortener 已有 `README`，ff14 沒有也沒關係）

### Step 11: 把規劃文件納入 repo

```bash
mkdir -p docs
cp <user 的 outputs 路徑>/FF14_MarketWatch_Plan.md docs/
cp <user 的 outputs 路徑>/M0_Handoff_Brief.md docs/
```

### Step 12: 第一次 commit

```bash
cd D:\ForCoding\GoProject\src\projects-monorepo
git add .
git commit -m "M0: initial monorepo with urlshortener migrated and ff14-marketwatch skeleton"
```

**不要 push**，讓使用者先 review 並建立遠端 repo。

---

## 4. 驗收條件（Acceptance Criteria）

把這節原樣 copy 進你最後的回報訊息，逐項打勾。

- [ ] `D:\ForCoding\GoProject\src\projects-monorepo\` 存在，包含 `go.work`、`docker-compose.yml`、`Makefile`、`README.md`
- [ ] `apps/urlshortener/` 內 `grep -r "github.com/BrianChou-git/urlshortener" .` **無**結果
- [ ] `cd apps/urlshortener && go build ./...` 成功
- [ ] `cd apps/urlshortener && go test ./...` 全綠
- [ ] `cd apps/ff14-marketwatch && go build ./...` 成功
- [ ] `go work sync`（在 monorepo 根目錄執行）無錯
- [ ] `make dev-up` 起來後：
  - [ ] `curl http://localhost:8080/health` 回 200
  - [ ] `curl http://localhost:8081/health` 回 200 且 body 含 `"status":"ok"`
  - [ ] `docker exec monorepo-postgres psql -U postgres -lqt | cut -d \| -f 1` 列表中**同時**含 `urlshortener` 與 `ff14_marketwatch`
- [ ] `apps/urlshortener/.env` **不在** repo 中（被 .gitignore 排除）
- [ ] 第一次 commit 已建立但**未 push**

---

## 5. 不在範圍內的事（不要做）

- 不要寫 ff14-marketwatch 的業務邏輯（Universalis client、wiki scraper、API handlers）—— 那是 M1~M3
- 不要實作四個共用 packages 內部 —— 只建骨架
- 不要建 GitHub repo 或 push 任何東西 —— 留給使用者
- 不要碰舊位置 `D:\ForCoding\GoProject\src\urlshortener\` —— 是備份
- 不要動 `D:\ForCoding\GoProject\src\PlayGround\` —— 與本任務無關
- 不要改 urlshortener 的業務邏輯，只改 import path 與檔案位置

---

## 6. 遇到狀況時的處理原則

| 狀況 | 應對 |
|---|---|
| urlshortener 測試在新位置跑不過 | 先確認是不是 import path 沒改乾淨；如果是測試邏輯本身問題，**回報給使用者**，不要自行修改業務邏輯 |
| Docker build 失敗（image pull / proxy） | 紀錄錯誤訊息，回報後續再處理；至少要確保 `go build` 與 `go test` 通過 |
| Go 版本不一致（local 不是 1.25） | 在所有 `go.mod` 與 `go.work` 統一指定 `go 1.25`，並回報使用者本機 Go 版本 |
| CI workflow 的 setup-go 版本怎麼填 | 沿用 urlshortener 原本的 `'1.26'`（雖然有點怪但保持一致） |
| 使用者本機是 Windows，Makefile 跑不動 | 紀錄但不解決；先確保 commands 本身在 WSL/Git Bash 能跑 |
| 任何一個 acceptance criterion 過不了 | **不要打勾**，誠實回報 |

---

## 7. 完成後請回報的內容

把以下資訊整理成一則訊息回給使用者：

1. 第 4 節的勾選清單（逐項打勾或標 ✗ + 原因）
2. 任何你做出但不在 brief 裡的決策（例如：發現某個 import 漏改、補了什麼 stub）
3. 任何 brief 內容你覺得需要修正的地方（給下次 M1 用）
4. 第一次 commit 的 SHA
5. 下一步建議：使用者該先做什麼（建 GitHub repo？跑 `make dev-up`？啟動 M1？）

---

## 8. 風險與小提醒

- **`.env` 一定要排除**：urlshortener 原本就有 `.env`，搬移時很容易帶進新 repo。Step 2 已寫明要刪，但實際做時請二次確認 `.gitignore` 與檔案存在性
- **render.yaml 保留但暫不動**：使用者之後可能會改部署平台（plan 文件提到 fly.io），M0 不需要處理部署
- **Module path 一旦 commit 後就難改**：執行 Step 3 前再三確認拼字（`projects-monorepo` 中間有 `-`，不是底線）
- **goose 與 sqlc 在 ff14 app 都先建 yaml/dir 但不跑**：因為 ff14 還沒有 migration 與 query；建好結構就好，避免 M2 時還要回頭設定
- **embed.FS 前端**：urlshortener 的 `cmd/api/assets/frontend/` 是被 embed 的前端 build artefact，搬移時整個資料夾要帶過去
