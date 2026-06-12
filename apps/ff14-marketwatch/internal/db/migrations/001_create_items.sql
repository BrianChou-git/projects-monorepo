-- +goose Up
CREATE TABLE items (
    id         BIGINT PRIMARY KEY,
    name_cn    TEXT        NOT NULL,
    name_tc    TEXT,
    name_en    TEXT,
    level      INT         NOT NULL,
    job        TEXT        NOT NULL,
    category   TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_items_job_level ON items(job, level);

-- +goose Down
DROP TABLE IF EXISTS items;
