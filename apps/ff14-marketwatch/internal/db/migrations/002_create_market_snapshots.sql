-- +goose Up
CREATE TABLE market_snapshots (
    id                    BIGSERIAL    PRIMARY KEY,
    item_id               BIGINT       NOT NULL REFERENCES items(id),
    world_or_dc           TEXT         NOT NULL,
    min_price_nq          INT,
    min_price_hq          INT,
    current_avg_price     NUMERIC(12,2),
    regular_sale_velocity NUMERIC(10,4),
    nq_sale_velocity      NUMERIC(10,4),
    hq_sale_velocity      NUMERIC(10,4),
    units_for_sale        INT,
    units_sold            INT,
    last_upload_time      TIMESTAMPTZ,
    fetched_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_snap_item_world_fetched
    ON market_snapshots(item_id, world_or_dc, fetched_at DESC);

-- +goose Down
DROP TABLE IF EXISTS market_snapshots;
