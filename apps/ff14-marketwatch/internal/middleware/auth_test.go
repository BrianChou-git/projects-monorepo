package middleware_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/middleware"
)

func newProtectedHandler(t *testing.T, called *bool) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*called = true
		w.WriteHeader(http.StatusOK)
	})
}

func TestRequireBearerToken_MissingHeader(t *testing.T) {
	var called bool
	h := middleware.RequireBearerToken("secret")(newProtectedHandler(t, &called))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/wiki", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
	if called {
		t.Error("expected next handler not to be called")
	}

	var body map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["error"] != "unauthorized" {
		t.Errorf("error = %q, want %q", body["error"], "unauthorized")
	}
}

func TestRequireBearerToken_WrongPrefix(t *testing.T) {
	var called bool
	h := middleware.RequireBearerToken("secret")(newProtectedHandler(t, &called))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/wiki", nil)
	req.Header.Set("Authorization", "Basic secret")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
	if called {
		t.Error("expected next handler not to be called")
	}
}

func TestRequireBearerToken_WrongToken(t *testing.T) {
	var called bool
	h := middleware.RequireBearerToken("secret")(newProtectedHandler(t, &called))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/wiki", nil)
	req.Header.Set("Authorization", "Bearer wrong-token")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
	if called {
		t.Error("expected next handler not to be called")
	}
}

func TestRequireBearerToken_CorrectToken(t *testing.T) {
	var called bool
	h := middleware.RequireBearerToken("secret")(newProtectedHandler(t, &called))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/wiki", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rr.Code)
	}
	if !called {
		t.Error("expected next handler to be called")
	}
}

func TestRequireBearerToken_EmptyToken(t *testing.T) {
	var called bool
	h := middleware.RequireBearerToken("secret")(newProtectedHandler(t, &called))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scrape/wiki", nil)
	req.Header.Set("Authorization", "Bearer ")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
	if called {
		t.Error("expected next handler not to be called")
	}
}
