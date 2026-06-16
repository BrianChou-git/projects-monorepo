package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewAdminHandler(t *testing.T) {
	h := NewAdminHandler(nil)
	if h == nil {
		t.Fatal("expected non-nil AdminHandler")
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

	// Use nil scraper — handler validates limit before calling the service.
	h := NewAdminHandler(nil)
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
