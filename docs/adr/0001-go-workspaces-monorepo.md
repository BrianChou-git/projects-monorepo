# ADR-0001: Go Workspaces for the Monorepo

## Status

Accepted

## Context

The project contains two Go applications — a pre-existing `urlshortener` and the new `ff14-marketwatch` — that share infrastructure (PostgreSQL instance, CI, deployment config) but have independent release cycles and dependency trees. A monorepo approach was preferred so both apps could share `packages/` modules and CI configuration without duplicating setup.

The question was how to structure the module boundaries inside a single Git repository.

## Decision

We use **Go Workspaces** (`go.work`, introduced in Go 1.18) to manage the monorepo. Each application remains an independent `go.mod` module; the workspace file declares all modules so they resolve each other locally during development without publishing to a module proxy.

## Consequences

**Benefits:**
- Each app retains a clean, independent `go.mod` — separate dependency trees, independent versioning, no accidental coupling
- Workspace-local packages (`packages/httpclient`, etc.) resolve via `go.work` during development and via `replace` directives in `go.mod` during Docker/CI builds — no external module proxy required
- Native `go` toolchain support; no extra build tools to install
- CI matrix builds can test each app independently via path filters

**Trade-offs / costs:**
- `go.work` is invisible to `go build` in module-only mode (e.g., Docker `GOWORK=off`). Every app `go.mod` must include a `replace` directive pointing to the workspace-local package path, or Docker builds fail silently with a proxy lookup error. See CLAUDE.md "Monorepo Docker / workspace-local module 模式" for the canonical pattern.
- `go get` in workspace mode updates `go.work.sum` but not the app's own `go.mod`. Any new external dependency must be manually added to `apps/<app>/go.mod` and followed by `go mod tidy`.

**Alternatives considered and rejected:**
- **Single `go.mod` at root** — all apps share one module; no boundary enforcement, dependency bleed between apps, harder to version independently. Rejected for coupling reasons.
- **Bazel** — powerful but adds significant toolchain complexity that is disproportionate for a two-app side project. Rejected for overhead and learning cost.

---

## 中文摘要

本 repo 含兩個 Go app（urlshortener、ff14-marketwatch），選用 **Go Workspaces**（`go.work`）管理 monorepo。各 app 保有獨立 `go.mod`，workspace 讓本地開發跨模組跳轉零成本；共用 `packages/` 模組透過 `replace` directive 在 Docker/CI 的 `GOWORK=off` 模式下仍能正常解析。主要代價是 `go get` 不更新 app 自身的 `go.mod`，加新 dep 時需手動編輯再 `go mod tidy`。替代方案（single module / Bazel）因邊界問題或複雜度過高而否決。
