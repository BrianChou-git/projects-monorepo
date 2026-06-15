package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/go-chi/chi/v5"
)

// newTestItemsRouter wires up ItemsHandler into a chi router for testing.
// The service is nil-queried — only cursor/limit validation tests work without a DB.
func newTestItemsRouter(svc *service.ItemService) http.Handler {
	r := chi.NewRouter()
	h := NewItemsHandler(svc)
	r.Get("/api/v1/items", h.List)
	r.Get("/api/v1/items/{id}", h.Get)
	r.Get("/api/v1/items/{id}/history", h.History)
	return r
}

func TestItemsHandler_List_invalidLimit(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  int
	}{
		{"limit=0", "?limit=0", http.StatusBadRequest},
		{"limit=999", "?limit=999", http.StatusBadRequest},
		{"limit=abc", "?limit=abc", http.StatusBadRequest},
	}
	// Use nil service — handler validates params before calling service
	h := NewItemsHandler(nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/items"+tt.query, nil)
			rr := httptest.NewRecorder()
			h.List(rr, req)
			if rr.Code != tt.want {
				t.Errorf("status = %d, want %d", rr.Code, tt.want)
			}
			var body map[string]string
			_ = json.NewDecoder(rr.Body).Decode(&body)
			if body["error"] == "" {
				t.Errorf("expected error field in body, got %v", body)
			}
		})
	}
}

func TestItemsHandler_List_invalidCursor(t *testing.T) {
	h := NewItemsHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/items?cursor=garbage!!!", nil)
	rr := httptest.NewRecorder()
	h.List(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
	var body map[string]string
	_ = json.NewDecoder(rr.Body).Decode(&body)
	if body["error"] != "invalid cursor" {
		t.Errorf("error = %q, want 'invalid cursor'", body["error"])
	}
}

func TestItemsHandler_Get_invalidID(t *testing.T) {
	r := chi.NewRouter()
	h := NewItemsHandler(nil)
	r.Get("/api/v1/items/{id}", h.Get)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/items/abc", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestItemsHandler_History_invalidID(t *testing.T) {
	r := chi.NewRouter()
	h := NewItemsHandler(nil)
	r.Get("/api/v1/items/{id}/history", h.History)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/items/notanid/history", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestItemsHandler_History_invalidDays(t *testing.T) {
	r := chi.NewRouter()
	h := NewItemsHandler(nil)
	r.Get("/api/v1/items/{id}/history", h.History)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/items/1234/history?days=999", nil)
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rr.Code)
	}
}

func TestCursorRoundtrip(t *testing.T) {
	id := int64(12345)
	encoded := encodeCursor(id)
	decoded, err := decodeCursor(encoded)
	if err != nil {
		t.Fatalf("decodeCursor error: %v", err)
	}
	if decoded != id {
		t.Errorf("decoded = %d, want %d", decoded, id)
	}
}

func TestDecodeCursor_empty(t *testing.T) {
	id, err := decodeCursor("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != 0 {
		t.Errorf("got %d, want 0", id)
	}
}
