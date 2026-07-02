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

-- name: ListItemsPaged :many
SELECT * FROM items
WHERE
    (sqlc.narg('job')::text IS NULL OR job = sqlc.narg('job')) AND
    (sqlc.narg('min_level')::int IS NULL OR level >= sqlc.narg('min_level')) AND
    (sqlc.narg('max_level')::int IS NULL OR level <= sqlc.narg('max_level')) AND
    (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')) AND
    (sqlc.narg('name_contains')::text IS NULL OR name_cn ILIKE '%' || sqlc.narg('name_contains') || '%' OR name_tc ILIKE '%' || sqlc.narg('name_contains') || '%')
ORDER BY array_position(sqlc.arg('job_order')::text[], job), level, id
LIMIT sqlc.arg('page_limit')::int OFFSET sqlc.arg('page_offset')::int;

-- name: CountItemsFiltered :one
SELECT count(*) FROM items
WHERE
    (sqlc.narg('job')::text IS NULL OR job = sqlc.narg('job')) AND
    (sqlc.narg('min_level')::int IS NULL OR level >= sqlc.narg('min_level')) AND
    (sqlc.narg('max_level')::int IS NULL OR level <= sqlc.narg('max_level')) AND
    (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')) AND
    (sqlc.narg('name_contains')::text IS NULL OR name_cn ILIKE '%' || sqlc.narg('name_contains') || '%' OR name_tc ILIKE '%' || sqlc.narg('name_contains') || '%');

-- name: ListItemsFiltered :many
SELECT * FROM items
WHERE
    (sqlc.narg('job')::text IS NULL OR job = sqlc.narg('job')) AND
    (sqlc.narg('min_level')::int IS NULL OR level >= sqlc.narg('min_level')) AND
    (sqlc.narg('max_level')::int IS NULL OR level <= sqlc.narg('max_level')) AND
    (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')) AND
    (sqlc.narg('name_contains')::text IS NULL OR name_cn ILIKE '%' || sqlc.narg('name_contains') || '%' OR name_tc ILIKE '%' || sqlc.narg('name_contains') || '%') AND
    (sqlc.narg('after_id')::bigint IS NULL OR id > sqlc.narg('after_id'))
ORDER BY id
LIMIT sqlc.arg('limit_plus_one')::int;
