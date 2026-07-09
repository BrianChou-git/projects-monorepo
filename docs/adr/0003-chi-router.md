# ADR-0003: chi Router (vs net/http ServeMux / gin)

## Status

Accepted

## Context

`ff14-marketwatch` needs an HTTP router that can handle:
- Parametric routes (`/items/{id}`, `/items/{id}/history`)
- Middleware stacking (request ID, logging, recovery, CORS, bearer auth, per-route timeouts)
- Sub-routers with scoped middleware (e.g., `/api/v1/admin` with auth + a longer timeout than the default)
- Separate routing for HTML pages and JSON API under the same server

The project already used `chi` in `urlshortener` (pre-existing) and had familiarity with it. The decision here records why `chi` was chosen over plausible alternatives and documents lessons learned from its middleware behavior.

## Decision

We use **`github.com/go-chi/chi/v5`** as the HTTP router for `ff14-marketwatch`, consistent with `urlshortener`.

Sub-routers use `r.Route("/api/v1/admin", ...)` with scoped middleware (`RequireBearerToken`, per-handler `context.WithTimeout`). The global router carries only `RequestID`, `Logger`, and `Recoverer`; no global `Timeout` middleware.

## Consequences

**Benefits:**
- Pure `net/http` compatible — handlers are `http.HandlerFunc`, no framework lock-in on the handler signature
- Composable middleware via `r.Use()` / `r.Route()` sub-routers; each route group can carry its own auth or timeout
- Lightweight (~1,500 lines); no magic, easy to read stack traces
- CORS via `go-chi/cors` integrates cleanly into the middleware chain

**Trade-offs / costs:**
- **`middleware.Timeout` nesting trap**: Chi's `middleware.Timeout(d)` wraps the request context with `context.WithTimeout`. When an outer (shorter) `Timeout` and an inner (longer) `Timeout` are stacked, the inner can never extend the outer's deadline — Go's `context.WithTimeout` takes the earlier of the two. We discovered the global `Timeout(60s)` was silently killing the admin scrape that legitimately needs ~5 minutes. Fix: removed the global `Timeout`; admin handlers use `context.WithTimeout(r.Context(), ...)` per-handler. See CLAUDE.md.
- **`middleware.RealIP` is deprecated** (staticcheck SA1019) due to IP-spoofing risk; omitted from our middleware stack.
- **CORS preflight** requires `Access-Control-Request-Method` header to get a proper 200 from `go-chi/cors`. OPTIONS without that header returns 405 by default; we added a `r.MethodNotAllowed` fallback to normalize it.

**Alternatives considered and rejected:**
- **`net/http` ServeMux (Go 1.22+)** — now supports path parameters and method routing natively. Viable for greenfield projects, but lacks middleware composition primitives (`r.Use`, sub-routers) without wrapper boilerplate. Rejected for middleware ergonomics.
- **Gin** — faster benchmarks, popular ecosystem. However, its `gin.Context` diverges from `net/http`, making handlers less portable, and its "batteries included" approach adds more than this project needs. Rejected for portability and simplicity.
- **Echo** — similar trade-off to Gin. Rejected for the same reasons.

---

## 中文摘要

HTTP router 選 **chi v5**，與既有 urlshortener 一致。chi 完全相容 `net/http`，handler 不被框架鎖定；sub-router 的 `r.Route()` 讓 `/api/v1/admin` 可獨立掛 bearer auth middleware。踩到的關鍵坑：`middleware.Timeout` 巢狀時內層無法放寬外層 deadline，全域 `Timeout(60s)` 會默默砍掉需要 5 分鐘的 admin scrape——解法是移除全域 Timeout、改用 per-handler `context.WithTimeout`。`net/http` ServeMux（1.22+）已有路由參數但缺 middleware 組合語法；Gin/Echo 因 Context 不相容 `net/http` 而否決。
