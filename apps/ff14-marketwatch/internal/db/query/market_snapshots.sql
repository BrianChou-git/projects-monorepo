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
