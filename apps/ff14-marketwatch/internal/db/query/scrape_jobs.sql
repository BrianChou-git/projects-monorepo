-- name: CreateScrapeJob :one
INSERT INTO scrape_jobs (job_type, status, started_at)
VALUES ($1, 'running', NOW())
RETURNING id;

-- name: FinishScrapeJob :exec
UPDATE scrape_jobs
SET status = $2, items_count = $3, error = $4, finished_at = NOW()
WHERE id = $1;

-- name: ListRecentScrapeJobs :many
SELECT * FROM scrape_jobs ORDER BY started_at DESC LIMIT $1;
