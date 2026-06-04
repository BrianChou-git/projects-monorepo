package handler_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apperrors"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/handler"
	"github.com/go-chi/chi/v5"
)

func chiContext(req *http.Request, key, val string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, val)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func TestRedirect_Success(t *testing.T) {
	svc := &mockService{
		getURLFn: func(ctx context.Context, code string) (string, error) {
			return "https://www.google.com", nil
		},
	}
	h := handler.NewHandler(svc)

	req := chiContext(httptest.NewRequest(http.MethodGet, "/abc123", nil), "code", "abc123")
	w := httptest.NewRecorder()

	h.Redirect(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected 302, got %d", w.Code)
	}
	if w.Header().Get("Location") != "https://www.google.com" {
		t.Errorf("expected redirect to https://www.google.com, got %s", w.Header().Get("Location"))
	}
}

func TestRedirect_NotFound(t *testing.T) {
	svc := &mockService{
		getURLFn: func(ctx context.Context, code string) (string, error) {
			return "", apperrors.ErrNotFound
		},
	}
	h := handler.NewHandler(svc)

	req := chiContext(httptest.NewRequest(http.MethodGet, "/xxxxxx", nil), "code", "xxxxxx")
	w := httptest.NewRecorder()

	h.Redirect(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestRedirect_Expired(t *testing.T) {
	svc := &mockService{
		getURLFn: func(ctx context.Context, code string) (string, error) {
			return "", apperrors.ErrExpired
		},
	}
	h := handler.NewHandler(svc)

	req := chiContext(httptest.NewRequest(http.MethodGet, "/abc123", nil), "code", "abc123")
	w := httptest.NewRecorder()

	h.Redirect(w, req)

	if w.Code != http.StatusGone {
		t.Errorf("expected 410, got %d", w.Code)
	}
}
