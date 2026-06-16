package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/go-chi/chi/v5"
)

func newTestDashboardRouter(svc *service.DashboardService) http.Handler {
	r := chi.NewRouter()
	h := NewDashboardHandler(svc)
	r.Get("/api/v1/dashboard", h.Get)
	return r
}

func TestDashboardHandler_invalidLimit(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{"limit=0", "?limit=0"},
		{"limit=999", "?limit=999"},
		{"limit=abc", "?limit=abc"},
	}
	h := NewDashboardHandler(nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard"+tt.query, nil)
			rr := httptest.NewRecorder()
			h.Get(rr, req)
			if rr.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rr.Code)
			}
			var body map[string]string
			_ = json.NewDecoder(rr.Body).Decode(&body)
			if body["error"] == "" {
				t.Errorf("expected error field in body, got %v", body)
			}
		})
	}
}

func TestDashboardHandler_defaultWorld(t *testing.T) {
	// Without a DB, we can't test the happy path fully.
	// This confirms the handler doesn't panic on a nil service when limit is invalid.
	h := NewDashboardHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard?limit=0", nil)
	rr := httptest.NewRecorder()
	h.Get(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

// newTestDashboardRouter is declared above; ensure it compiles.
var _ = newTestDashboardRouter
