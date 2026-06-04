package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apperrors"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apptypes"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/handler"
)

func TestStats_Success(t *testing.T) {
	svc := &mockService{
		getStatsFn: func(ctx context.Context, code string) (*apptypes.StatsResult, error) {
			return &apptypes.StatsResult{
				ShortCode:   "abc123",
				OriginalURL: "https://www.google.com",
				ClickCount:  5,
				CreatedAt:   time.Now(),
			}, nil
		},
	}
	h := handler.NewHandler(svc)

	req := chiContext(httptest.NewRequest(http.MethodGet, "/stats/abc123", nil), "code", "abc123")
	w := httptest.NewRecorder()

	h.Stats(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["short_code"] != "abc123" {
		t.Errorf("expected short_code abc123, got %v", resp["short_code"])
	}
	if resp["click_count"] != float64(5) {
		t.Errorf("expected click_count 5, got %v", resp["click_count"])
	}
}

func TestStats_NotFound(t *testing.T) {
	svc := &mockService{
		getStatsFn: func(ctx context.Context, code string) (*apptypes.StatsResult, error) {
			return nil, apperrors.ErrNotFound
		},
	}
	h := handler.NewHandler(svc)

	req := chiContext(httptest.NewRequest(http.MethodGet, "/stats/xxxxxx", nil), "code", "xxxxxx")
	w := httptest.NewRecorder()

	h.Stats(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}
