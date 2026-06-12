-- +goose Up
CREATE VIEW latest_market AS
SELECT DISTINCT ON (item_id, world_or_dc) *
FROM market_snapshots
ORDER BY item_id, world_or_dc, fetched_at DESC;

-- +goose Down
DROP VIEW IF EXISTS latest_market;
