-- +goose Up
CREATE TABLE urls (
    id           BIGSERIAL     PRIMARY KEY,
    short_code   VARCHAR(6)    NOT NULL,
    original_url TEXT          NOT NULL,
    click_count  BIGINT        NOT NULL DEFAULT 0,
    expires_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_urls_short_code
    ON urls (short_code);

CREATE INDEX idx_urls_expires_at
    ON urls (expires_at)
    WHERE expires_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS urls;