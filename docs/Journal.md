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
