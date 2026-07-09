# ADR-0002: PostgreSQL + sqlc + goose (No ORM)

## Status

Accepted

## Context

`ff14-marketwatch` needs to persist three kinds of data: a semi-static item catalog (`items`), time-series price snapshots (`market_snapshots`), and scrape job records (`scrape_jobs`). The project already uses PostgreSQL for `urlshortener`, so the infrastructure was available. The choice of *how* to interact with Postgres from Go remained open.

Key requirements:
- Type-safe DB access without runtime reflection magic
- Testability: service-layer unit tests should not require a live database
- Schema versioning with a clear migration history
- The team's existing Go expertise, not a new query language or ORM DSL

## Decision

We use **PostgreSQL 16** as the database, **sqlc** for compile-time SQL-to-Go codegen, and **goose** for schema migrations.

- `goose` migration files live in `internal/db/migrations/` and are embedded via `//go:embed` into the binary (no external migration files at runtime)
- `sqlc` reads `internal/db/query/*.sql` and generates typed `*db.Queries` structs
- Service functions accept small, method-specific interfaces (e.g., `ItemUpdater`) rather than the concrete `*db.Queries` type, enabling mock injection in unit tests (Interface Segregation Principle)

## Consequences

**Benefits:**
- SQL is plain, readable, and version-controlled — no ORM DSL to learn
- sqlc catches SQL errors at code generation time, not at runtime
- ISP interfaces (`ItemUpdater`, `dashboardGetter`, etc.) let each service layer declare only the DB methods it actually calls; unit tests inject fakes without a real database
- `goose` embedded migrations mean a single binary handles its own schema bootstrap on startup

**Trade-offs / costs:**
- sqlc v1.31.0 has unstable type inference for `NUMERIC` computed columns in `SELECT` — expressions like `(numeric_col × numeric_col)` may generate `int32` or `interface{}`. Workaround: move arithmetic to the Go service layer; use `::float8` casts only where sqlc must SELECT the result. See CLAUDE.md.
- `//go:embed` paths cannot traverse `..` — the embed declaration must live in the same package as the embedded files. We expose `db.MigrationsFS` from `internal/db/migrations_embed.go` for use in `main.go`.
- Schema changes require new migration files (never edit existing ones); any raw SQL debugging must match the goose-applied schema version.

**Alternatives considered and rejected:**
- **GORM** — active-record ORM; hides SQL, makes query optimization harder to reason about, and introduces implicit behavior (auto-migrations, callbacks). Rejected for transparency and control reasons.
- **ent** — code-generated schema DSL; powerful but imposes its own graph-based abstraction layer. Rejected for complexity disproportionate to the project scale.
- **Hand-written pgx queries (no codegen)** — maximum control but loses compile-time SQL checking and generates boilerplate scan code. Rejected in favor of sqlc's type safety.

---

## 中文摘要

資料層選 **PostgreSQL 16 + sqlc（compile-time codegen）+ goose（embedded migration）**，不使用 ORM。sqlc 把 `*.sql` 轉成型別安全的 Go 函式，compile 時就能抓 SQL 錯誤；goose migration 嵌入 binary，啟動即自動升版。Service 層每個函式只宣告所需的最小 interface（ISP），unit test 可注入 fake 不起真實 DB。主要代價是 sqlc 對 `NUMERIC` 計算欄位型別推斷不穩定，複雜計算需移至 Go service 層。GORM / ent 因過多隱式行為或複雜度而否決。
