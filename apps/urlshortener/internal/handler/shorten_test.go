package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apptypes"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/handler"
)

func TestShorten_Success(t *testing.T) {
	svc := &mockService{
		createURLFn: func(ctx context.Context, params apptypes.CreateURLParams) (*apptypes.CreateURLResult, error) {
			return &apptypes.CreateURLResult{
				ShortCode: "abc123",
				ShortURL:  "http://localhost:8080/abc123",
			}, nil
		},
	}
	h := handler.NewHandler(svc)

	body := `{"original_url": "https://www.google.com"}`
	req := httptest.NewRequest(http.MethodPost, "/shorten", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Shorten(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d", w.Code)
	}

	var resp map[string]string
	json.NewDecoder(w.Body).Decode(&resp)
	if resp["short_code"] != "abc123" {
		t.Errorf("expected short_code abc123, got %s", resp["short_code"])
	}
}

func TestShorten_MissingURL(t *testing.T) {
	h := handler.NewHandler(&mockService{})

	body := `{}`
	req := httptest.NewRequest(http.MethodPost, "/shorten", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Shorten(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestShorten_InvalidURL(t *testing.T) {
	h := handler.NewHandler(&mockService{})

	body := `{"original_url": "not-a-url"}`
	req := httptest.NewRequest(http.MethodPost, "/shorten", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Shorten(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestShorten_ExpiredExpiresAt(t *testing.T) {
	h := handler.NewHandler(&mockService{})

	past := time.Now().Add(-1 * time.Hour).Format(time.RFC3339)
	body := `{"original_url": "https://www.google.com", "expires_at": "` + past + `"}`
	req := httptest.NewRequest(http.MethodPost, "/shorten", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Shorten(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}
