# Architecture Decision Records

This directory records significant architectural decisions made during the development of `ff14-marketwatch`.

Each ADR follows the template in [0000-template.md](0000-template.md): **Status → Context → Decision → Consequences → 中文摘要**.

| # | Title | Status |
|---|---|---|
| [0001](0001-go-workspaces-monorepo.md) | Go Workspaces for the monorepo (vs single module / Bazel) | Accepted |
| [0002](0002-postgresql-sqlc-goose.md) | PostgreSQL + sqlc + goose (no ORM) | Accepted |
| [0003](0003-chi-router.md) | chi router (vs net/http ServeMux / gin) | Accepted |
| [0004](0004-htmx-templ-tailwind.md) | htmx + templ + Tailwind v4 (vs React SPA) | Accepted |
| [0005](0005-wiki-rendered-html-cloudflare.md) | Wiki: rendered HTML + Cloudflare workaround (vs wikitext API) | Accepted |
| [0006](0006-revenue-naming.md) | Revenue naming instead of "ROI" (v1 excludes craft cost) | Accepted |
