-- name: UpsertItem :exec
INSERT INTO items (id, name_cn, level, job, category)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO UPDATE SET
    name_cn    = EXCLUDED.name_cn,
    level      = EXCLUDED.level,
    job        = EXCLUDED.job,
    category   = EXCLUDED.category,
    updated_at = NOW();

-- name: UpdateItemTranslation :exec
UPDATE items
SET name_tc = $2, name_en = $3, updated_at = NOW()
WHERE id = $1;

-- name: GetItem :one
SELECT * FROM items WHERE id = $1;

-- name: ListItemsByJob :many
SELECT * FROM items WHERE job = $1 ORDER BY level, id;

-- name: ListAllItems :many
SELECT * FROM items ORDER BY job, level, id;

-- name: CountItems :one
SELECT COUNT(*) FROM items;

-- name: CountItemsMissingTC :one
SELECT COUNT(*) FROM items WHERE name_tc IS NULL;
