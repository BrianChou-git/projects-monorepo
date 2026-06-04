-- name: CreateURL :one
INSERT INTO urls (short_code, original_url, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetURLByCode :one
SELECT * FROM urls
WHERE short_code = $1;

-- name: IncrementClickCount :exec
UPDATE urls
SET    click_count = click_count + 1
WHERE  short_code = $1;

-- name: GetStats :one
SELECT short_code, original_url, click_count, expires_at, created_at
FROM   urls
WHERE  short_code = $1;

-- name: GetTopURLs :many
SELECT short_code, original_url, click_count, created_at
FROM urls
ORDER BY click_count DESC
LIMIT $1;