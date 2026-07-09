# ADR-0004: htmx + templ + Tailwind v4 (vs React SPA)

## Status

Accepted

## Context

`ff14-marketwatch` needs a browser UI with three pages: a Dashboard (revenue leaderboard), an Items list (with filters and pagination), and an Item detail page (with a 7-day price trend chart). The tech plan initially listed Next.js + TanStack Query as the recommended option for demonstrating full-stack ability.

After completing the backend (M3c), the decision was revisited with two concrete constraints in mind:
1. **Single binary deployment goal**: the project targets Render free tier; keeping everything in one Go binary eliminates a separate Node.js build step and a separate static hosting target.
2. **Go expertise over frontend ecosystem**: the primary portfolio signal is Go architecture; adding a full React/TypeScript SPA would shift the narrative toward frontend tooling and away from the Go design decisions.

The pages need partial updates (filter changes, pagination) without full reloads, but do not require rich client-side interactivity (no drag-and-drop, no real-time WebSocket updates in v1).

## Decision

We use **htmx** for server-driven partial page updates, **templ** (Go HTML template compiler) for type-safe server-side rendering, and **Tailwind CSS v4 standalone CLI** for utility-first styling — all compiled into the single Go binary.

Key implementation details:
- `templ` compiles `.templ` files to `*_templ.go` at development time; generated files are committed to Git so Docker/CI builds do not require the `templ` CLI
- Tailwind is the standalone binary (not npm); compiled `tailwind.css` is committed so Docker/CI builds require no Node.js
- Static assets (`tailwind.css`, `htmx.min.js`) are embedded via `//go:embed` into the binary
- Server-side SVG is used for the price trend chart (no JS chart library, no CDN dependency)

## Consequences

**Benefits:**
- True single-binary deployment: `go build` produces one executable that serves HTML, static assets, and the JSON API
- No Node.js, no npm, no CDN dependencies at runtime — works on any Go-capable host
- `templ` provides compile-time type checking on template function calls (vs `html/template` strings)
- Server-rendered HTML with htmx partial updates is sufficient for all v1 interactions
- The SVG chart requires zero JS and zero CDN calls; it renders correctly even when JS is disabled

**Trade-offs / costs:**
- No rich client-side interactivity: hover tooltips on SVG chart data points, real-time updates, drag-and-drop — all would require additional JS. This is an accepted v1 limitation.
- Tailwind v4 (CSS-first, `@import "tailwindcss"` config) differs from v3's `tailwind.config.js` + `@tailwind` directives. The standalone CLI's latest binary is v4; following v3 tutorials leads to broken builds.
- New `.templ` files using new Tailwind utility classes require re-running `tailwind-build` and committing the updated `tailwind.css`. Forgetting this step produces visually broken pages. See CLAUDE.md.
- `*_templ.go` generated files must be committed. Gitignoring them breaks Docker/CI builds.

**Alternatives considered and rejected:**
- **Next.js + TanStack Query** — strong portfolio signal for full-stack React, but adds a separate frontend build pipeline, separate deployment target, and shifts the portfolio narrative away from Go. Rejected for deployment complexity and focus.
- **SvelteKit** — similar trade-off to Next.js; smaller ecosystem. Rejected for the same reasons.
- **Go `html/template`** — standard library, zero dependencies. Lacks compile-time type checking on template function calls; typos in template variable names surface only at runtime. Rejected in favor of `templ`'s type safety.

---

## 中文摘要

前端選 **htmx + templ + Tailwind CSS v4 standalone**，全部編譯進同一支 Go binary，無 Node.js / npm 依賴，維持「single binary 部署」目標。templ 提供 compile-time 型別安全的模板渲染；server-side SVG 做走勢圖、零 CDN。主要代價是缺乏豐富 client-side 互動（hover tooltip、即時更新等 v1 先不做），且 Tailwind v4 CSS-first 設定與 v3 教學不同、新 template 用到新 class 需重建 CSS。Next.js / SvelteKit 因增加前端建構管線且轉移 portfolio 敘事方向而否決。
