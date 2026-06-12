# M3a Discovery Notes

## 0. xivapi/ffxiv-datamining EN CSV commit pin

Ran `gh api repos/xivapi/ffxiv-datamining/commits/master --jq .sha` on 2026-06-11 and got:

```
1b5c1af6a79063015f53fda7752cc84ff0545342
```

This is pinned in `TRANSLATION_EN_CSV_URL` default and `.env.example`.

## 1. CSV format sampling

### TC (thewakingsands/ffxiv-datamining-tc) — Item.csv

- **3-line header**: row 1 = position index (`key`, `0`, `1`, …), row 2 = column names, row 3 = type annotations.
- Row 2 at index 0 is `#` (ID), index 1 is `Singular`, index 10 is `Name`.
- Empty rows (placeholder items): `Singular` column is empty string. Skipped.
- File size: ~3 MB. Parsed fully in-memory with no issue.
- Parser finds `Name` and `Singular` indices dynamically from row 2 — no hardcoded indices.

### EN (xivapi/ffxiv-datamining) — csv/en/Item.csv

- **1-line header**: row 1 = column names directly.
- Row 1 at index 0 is `#` (ID), index 4 is `Name`.
- Empty rows: `Name` column is empty string. Skipped.
- File size: ~30 MB for the full CSV (this commit). Still fits in memory comfortably.
- Parser finds `Name` index dynamically from row 1.

## 2. Translation coverage results (2026-06-11)

After running `POST /api/v1/debug/db/refresh-items` on 1960 items in DB:

| Metric | Value |
|---|---|
| Items upserted from wiki | 1962 |
| Items in DB (unique IDs) | 1960 |
| Translations updated | 1960 |
| missing_tc | 0 |
| missing_en | 0 |
| name_tc coverage | 100% |
| name_en coverage | 100% |

Wiki scrape returns 1962 items (some items appear in multiple job pages → upsert deduplicates by ID → 1960 unique items in DB).

## 3. Docker build issue: missing go.sum entries

When `GOWORK=off` (required by Dockerfile), `go build` in Docker needs full `go.sum` entries for all indirect dependencies. `go get github.com/jackc/pgx/v5/pgxpool@v5.9.2` + `go mod tidy` resolved the missing `github.com/jackc/puddle/v2` entry.

**Lesson**: After adding a new direct dependency, always run `go mod tidy` before pushing to ensure go.sum is complete for Docker builds.

## 4. go:embed path constraint

`//go:embed` cannot traverse `..` directories. The migration SQL files are at `internal/db/migrations/*.sql`, so the embed directive was placed in `internal/db/migrations_embed.go` (same package, same directory level), exposing `db.MigrationsFS`. `main.go` uses this package-level var instead of a local embed.

## 5. goose embedded FS path

When using `goose.SetBaseFS(db.MigrationsFS)`, the directory argument to `goose.Up` must match the path as seen inside the FS — i.e., `"migrations"` (not `"internal/db/migrations"`), because the embed paths are relative to the package directory (`internal/db/`).
