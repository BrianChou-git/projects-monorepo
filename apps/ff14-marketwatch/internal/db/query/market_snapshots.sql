-- name: InsertMarketSnapshot :exec
INSERT INTO market_snapshots (
    item_id, world_or_dc,
    min_price_nq, min_price_hq, current_avg_price,
    regular_sale_velocity, nq_sale_velocity, hq_sale_velocity,
    units_for_sale, units_sold, last_upload_time
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
);

-- name: GetLatestMarketForItem :one
SELECT * FROM latest_market WHERE item_id = $1 AND world_or_dc = $2;

-- name: ListLatestMarketByWorld :many
SELECT * FROM latest_market WHERE world_or_dc = $1 ORDER BY item_id;

-- name: ListMarketHistoryForItem :many
SELECT * FROM market_snapshots
WHERE item_id = $1 AND world_or_dc = $2
  AND fetched_at >= NOW() - ($3::int * INTERVAL '1 day')
ORDER BY fetched_at DESC;

-- name: GetDashboardRevenue :many
SELECT
    i.id, i.name_cn, i.name_tc, i.name_en, i.level, i.job, i.category,
    lm.min_price_nq, lm.min_price_hq,
    lm.nq_sale_velocity, lm.hq_sale_velocity
FROM items i
INNER JOIN latest_market lm ON lm.item_id = i.id
WHERE lm.world_or_dc = $1
  AND (sqlc.narg('job')::text IS NULL OR i.job = sqlc.narg('job'))
  AND (COALESCE(lm.min_price_nq, 0) > 0 OR COALESCE(lm.min_price_hq, 0) > 0)
ORDER BY
    GREATEST(
        COALESCE(lm.min_price_nq, 0)::float8 * COALESCE(lm.nq_sale_velocity::float8, 0),
        COALESCE(lm.min_price_hq, 0)::float8 * COALESCE(lm.hq_sale_velocity::float8, 0)
    ) DESC, i.id ASC
LIMIT $2;
