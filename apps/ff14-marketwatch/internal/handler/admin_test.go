package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
)

// mockScraperSvc implements scraperSvc for unit tests.
type mockScraperSvc struct {
	wikiResult  *service.WikiScrapeResult
	wikiErr     error
	priceResult *service.PriceScrapeResult
	priceErr    error
	transResult *service.TranslationSyncResult
	transErr    error
	jobs        []db.ScrapeJob
	jobsErr     error
}

func (m *mockScraperSvc) ScrapeWiki(_ context.Context) (*service.WikiScrapeResult, error) {
	return m.wikiResult, m.wikiErr
}
func (m *mockScraperSvc) ScrapePrices(_ context.Context) (*service.PriceScrapeResult, error) {
	return m.priceResult, m.priceErr
}
func (m *mockScraperSvc) SyncTranslations(_ context.Context) (*service.TranslationSyncResult, error) {
	return m.transResult, m.transErr
}
func (m *mockScraperSvc) ListJobs(_ context.Context, _ int32) ([]db.ScrapeJob, error) {
	return m.jobs, m.jobsErr
}

func newAdminHandlerWithMock(m scraperSvc) *AdminHandler {
	return &AdminHandler{scraper: m}
}

func TestNewAdminHandler(t *testing.T) {
	h := NewAdminHandler(nil)
	if h == nil {
		t.Fatal("expected non-nil AdminHandler")
	}
}

func TestAdminHandler_ScrapeWiki_success(t *testing.T) {
	mock := &mockScraperSvc{
		wikiResult: &service.WikiScrapeResult{JobID: 1, ItemsUpserted: 1962, Duration: 5 * time.Second},
	}
	h := newAdminHandlerWithMock(mock)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/wiki", nil)
	rr := httptest.NewRecorder()
	h.ScrapeWiki(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rr.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["job_id"] != float64(1) {
		t.Errorf("job_id = %v, want 1", body["job_id"])
	}
	if body["items_upserted"] != float64(1962) {
		t.Errorf("items_upserted = %v, want 1962", body["items_upserted"])
	}
	if body["status"] != "success" {
		t.Errorf("status = %v, want success", body["status"])
	}
}

func TestAdminHandler_ScrapeWiki_upstreamError(t *testing.T) {
	mock := &mockScraperSvc{wikiErr: errors.New("wiki unreachable")}
	h := newAdminHandlerWithMock(mock)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/wiki", nil)
	rr := httptest.NewRecorder()
	h.ScrapeWiki(rr, req)

	if rr.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rr.Code)
	}
}

func TestAdminHandler_ScrapePrices_success(t *testing.T) {
	mock := &mockScraperSvc{
		priceResult: &service.PriceScrapeResult{JobID: 2, ItemsProcessed: 1962, SnapshotsInserted: 1962, Duration: 8 * time.Second},
	}
	h := newAdminHandlerWithMock(mock)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/prices", nil)
	rr := httptest.NewRecorder()
	h.ScrapePrices(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rr.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["snapshots_inserted"] != float64(1962) {
		t.Errorf("snapshots_inserted = %v, want 1962", body["snapshots_inserted"])
	}
}

func TestAdminHandler_ScrapePrices_upstreamError(t *testing.T) {
	mock := &mockScraperSvc{priceErr: errors.New("universalis 503")}
	h := newAdminHandlerWithMock(mock)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/prices", nil)
	rr := httptest.NewRecorder()
	h.ScrapePrices(rr, req)

	if rr.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rr.Code)
	}
}

func TestAdminHandler_SyncTranslations_success(t *testing.T) {
	mock := &mockScraperSvc{
		transResult: &service.TranslationSyncResult{JobID: 3, ItemsUpdated: 1960, MissingTC: 0, MissingEN: 0, Duration: 4 * time.Second},
	}
	h := newAdminHandlerWithMock(mock)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/sync/translations", nil)
	rr := httptest.NewRecorder()
	h.SyncTranslations(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rr.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["items_updated"] != float64(1960) {
		t.Errorf("items_updated = %v, want 1960", body["items_updated"])
	}
}

func TestAdminHandler_SyncTranslations_upstreamError(t *testing.T) {
	mock := &mockScraperSvc{transErr: errors.New("csv fetch failed")}
	h := newAdminHandlerWithMock(mock)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/sync/translations", nil)
	rr := httptest.NewRecorder()
	h.SyncTranslations(rr, req)

	if rr.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rr.Code)
	}
}

func TestAdminHandler_ListJobs_invalidLimit(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{"limit=0", "?limit=0"},
		{"limit=101", "?limit=101"},
		{"limit=abc", "?limit=abc"},
		{"limit=-5", "?limit=-5"},
	}

	h := newAdminHandlerWithMock(&mockScraperSvc{})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/jobs"+tt.query, nil)
			rr := httptest.NewRecorder()
			h.ListJobs(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rr.Code)
			}
			var body map[string]string
			if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body["error"] == "" {
				t.Errorf("expected error field in body, got %v", body)
			}
		})
	}
}

func TestAdminHandler_ListJobs_success(t *testing.T) {
	now := time.Now().UTC()
	count := int32(5)
	mock := &mockScraperSvc{
		jobs: []db.ScrapeJob{
			{
				ID:         1,
				JobType:    "wiki_items",
				Status:     "success",
				ItemsCount: sql.NullInt32{Int32: count, Valid: true},
				StartedAt:  now,
				FinishedAt: sql.NullTime{Time: now.Add(10 * time.Second), Valid: true},
				Error:      sql.NullString{},
			},
		},
	}
	h := newAdminHandlerWithMock(mock)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/jobs?limit=5", nil)
	rr := httptest.NewRecorder()
	h.ListJobs(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rr.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["total"] != float64(1) {
		t.Errorf("total = %v, want 1", body["total"])
	}
	jobs := body["jobs"].([]any)
	job := jobs[0].(map[string]any)
	if job["job_type"] != "wiki_items" {
		t.Errorf("job_type = %v, want wiki_items", job["job_type"])
	}
	if job["items_count"] != float64(5) {
		t.Errorf("items_count = %v (want 5, not a SQL struct)", job["items_count"])
	}
	if job["error"] != nil {
		t.Errorf("error = %v, want null", job["error"])
	}
}

func TestAdminHandler_ListJobs_dbError(t *testing.T) {
	mock := &mockScraperSvc{jobsErr: errors.New("db connection lost")}
	h := newAdminHandlerWithMock(mock)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/jobs", nil)
	rr := httptest.NewRecorder()
	h.ListJobs(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rr.Code)
	}
}
