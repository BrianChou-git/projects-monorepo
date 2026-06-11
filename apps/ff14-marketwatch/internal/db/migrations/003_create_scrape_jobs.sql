-- +goose Up
CREATE TABLE scrape_jobs (
    id           BIGSERIAL    PRIMARY KEY,
    job_type     TEXT         NOT NULL,
    status       TEXT         NOT NULL,
    items_count  INT,
    error        TEXT,
    started_at   TIMESTAMPTZ  NOT NULL,
    finished_at  TIMESTAMPTZ
);

CREATE INDEX idx_scrape_jobs_started ON scrape_jobs(started_at DESC);

-- +goose Down
DROP TABLE IF EXISTS scrape_jobs;
