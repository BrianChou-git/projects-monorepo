package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
)

type scrapeJobDTO struct {
	ID         int64   `json:"id"`
	JobType    string  `json:"job_type"`
	Status     string  `json:"status"`
	ItemsCount *int32  `json:"items_count"`
	StartedAt  string  `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
	Error      *string `json:"error"`
}

func toScrapeJobDTO(j db.ScrapeJob) scrapeJobDTO {
	dto := scrapeJobDTO{
		ID:        j.ID,
		JobType:   j.JobType,
		Status:    j.Status,
		StartedAt: j.StartedAt.UTC().Format(time.RFC3339Nano),
	}
	if j.ItemsCount.Valid {
		v := j.ItemsCount.Int32
		dto.ItemsCount = &v
	}
	if j.FinishedAt.Valid {
		s := j.FinishedAt.Time.UTC().Format(time.RFC3339Nano)
		dto.FinishedAt = &s
	}
	if j.Error.Valid && j.Error.String != "" {
		dto.Error = &j.Error.String
	}
	return dto
}

// scraperSvc is the subset of service.ScraperService used by AdminHandler.
type scraperSvc interface {
	ScrapeWiki(ctx context.Context) (*service.WikiScrapeResult, error)
	ScrapePrices(ctx context.Context) (*service.PriceScrapeResult, error)
	SyncTranslations(ctx context.Context) (*service.TranslationSyncResult, error)
	ListJobs(ctx context.Context, limit int32) ([]db.ScrapeJob, error)
}

type AdminHandler struct {
	scraper scraperSvc
}

func NewAdminHandler(scraper *service.ScraperService) *AdminHandler {
	return &AdminHandler{scraper: scraper}
}

// ScrapeWiki handles POST /api/v1/admin/scrape/wiki.
func (h *AdminHandler) ScrapeWiki(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	result, err := h.scraper.ScrapeWiki(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, "scrape failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"job_id":           result.JobID,
		"status":           "success",
		"items_upserted":   result.ItemsUpserted,
		"duration_seconds": result.Duration.Seconds(),
	})
}

// ScrapePrices handles POST /api/v1/admin/scrape/prices.
func (h *AdminHandler) ScrapePrices(w http.ResponseWriter, r *http.Request) {
	// 9 worlds × ~20 batches × ~1s/batch ≈ 3 min; use 5 min for safety.
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	result, err := h.scraper.ScrapePrices(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, "scrape failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"job_id":             result.JobID,
		"status":             "success",
		"items_processed":    result.ItemsProcessed,
		"snapshots_inserted": result.SnapshotsInserted,
		"duration_seconds":   result.Duration.Seconds(),
	})
}

// SyncTranslations handles POST /api/v1/admin/sync/translations.
func (h *AdminHandler) SyncTranslations(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	result, err := h.scraper.SyncTranslations(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, "sync failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"job_id":           result.JobID,
		"status":           "success",
		"items_updated":    result.ItemsUpdated,
		"missing_tc":       result.MissingTC,
		"missing_en":       result.MissingEN,
		"duration_seconds": result.Duration.Seconds(),
	})
}

// ListJobs handles GET /api/v1/admin/jobs?limit=20.
func (h *AdminHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	limit := int32(20)
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			writeError(w, http.StatusBadRequest, "invalid limit (1-100)")
			return
		}
		limit = int32(n)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	jobs, err := h.scraper.ListJobs(ctx, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	dtos := make([]scrapeJobDTO, len(jobs))
	for i, j := range jobs {
		dtos[i] = toScrapeJobDTO(j)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"jobs":  dtos,
		"total": len(dtos),
	})
}
