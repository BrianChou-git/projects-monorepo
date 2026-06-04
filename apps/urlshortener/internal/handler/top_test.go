package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apptypes"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/handler"
)

func TestTop_Success(t *testing.T) {
	svc := &mockService{
		getTopURLsFn: func(ctx context.Context, limit int32) ([]apptypes.TopURLResult, error) {
			return []apptypes.TopURLResult{
				{ShortCode: "abc123", OriginalURL: "https://www.google.com", ShortURL: "http://localhost:8080/abc123", ClickCount: 10, CreatedAt: time.Now()},
				{ShortCode: "def456", OriginalURL: "https://www.github.com", ShortURL: "http://localhost:8080/def456", ClickCount: 5, CreatedAt: time.Now()},
			}, nil
		},
	}
	h := handler.NewHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/top", nil)
	w := httptest.NewRecorder()

	h.Top(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var resp []map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if len(resp) != 2 {
		t.Errorf("expected 2 results, got %d", len(resp))
	}
	if resp[0]["short_code"] != "abc123" {
		t.Errorf("expected abc123, got %v", resp[0]["short_code"])
	}
}

func TestTop_Empty(t *testing.T) {
	svc := &mockService{
		getTopURLsFn: func(ctx context.Context, limit int32) ([]apptypes.TopURLResult, error) {
			return []apptypes.TopURLResult{}, nil
		},
	}
	h := handler.NewHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/top", nil)
	w := httptest.NewRecorder()

	h.Top(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	var resp []map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	if len(resp) != 0 {
		t.Errorf("expected 0 results, got %d", len(resp))
	}
}
