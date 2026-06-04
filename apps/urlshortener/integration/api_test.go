//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"golang.org/x/time/rate"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/handler"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/middleware"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/service"
)

func setupTestServer(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()

	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set, skipping integration test")
	}

	sqlDB, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}

	// 取得專案根目錄的絕對路徑
	_, filename, _, _ := runtime.Caller(0)
	projectRoot := filepath.Join(filepath.Dir(filename), "..")
	migrationsDir := filepath.Join(projectRoot, "internal", "db", "migrations")

	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("failed to set dialect: %v", err)
	}
	if err := goose.Up(sqlDB, migrationsDir); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}

	queries := db.New(sqlDB)
	baseURL := os.Getenv("BASE_URL")
	svc := service.NewURLService(queries, baseURL)
	h := handler.NewHandler(svc)

	shortenLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/10), 100)
	redirectLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/60), 100)
	statsLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/30), 100)

	r := chi.NewRouter()
	r.Use(chiMiddleware.Recoverer)
	r.Get("/health", handler.Health)
	r.With(shortenLimiter.Middleware).Post("/shorten", h.Shorten)
	r.With(redirectLimiter.Middleware).Get("/{code}", h.Redirect)
	r.With(statsLimiter.Middleware).Get("/stats/{code}", h.Stats)

	srv := httptest.NewServer(r)

	t.Cleanup(func() {
		srv.Close()
		sqlDB.ExecContext(context.Background(), "TRUNCATE TABLE urls RESTART IDENTITY CASCADE")
		sqlDB.Close()
	})

	return srv, sqlDB
}

func TestIntegration_Health(t *testing.T) {
	srv, _ := setupTestServer(t)

	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
}

func TestIntegration_ShortenAndRedirect(t *testing.T) {
	srv, _ := setupTestServer(t)

	// 建立短網址
	body := `{"original_url": "https://www.google.com"}`
	resp, err := http.Post(srv.URL+"/shorten", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Errorf("expected 201, got %d", resp.StatusCode)
	}

	var result map[string]string
	json.NewDecoder(resp.Body).Decode(&result)
	shortCode := result["short_code"]
	if shortCode == "" {
		t.Fatal("expected short_code in response")
	}

	// Redirect
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse // 不跟隨 redirect
		},
	}
	resp2, err := client.Get(srv.URL + "/" + shortCode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusFound {
		t.Errorf("expected 302, got %d", resp2.StatusCode)
	}
	if resp2.Header.Get("Location") != "https://www.google.com" {
		t.Errorf("expected redirect to google, got %s", resp2.Header.Get("Location"))
	}
}

func TestIntegration_Stats(t *testing.T) {
	srv, _ := setupTestServer(t)

	// 建立短網址
	body := `{"original_url": "https://www.google.com"}`
	resp, err := http.Post(srv.URL+"/shorten", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	var result map[string]string
	json.NewDecoder(resp.Body).Decode(&result)
	shortCode := result["short_code"]

	// 查詢統計
	resp2, err := http.Get(srv.URL + "/stats/" + shortCode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp2.StatusCode)
	}

	var stats map[string]interface{}
	json.NewDecoder(resp2.Body).Decode(&stats)
	if stats["short_code"] != shortCode {
		t.Errorf("expected short_code %s, got %v", shortCode, stats["short_code"])
	}
}

func TestIntegration_NotFound(t *testing.T) {
	srv, _ := setupTestServer(t)

	resp, err := http.Get(srv.URL + "/xxxxxx")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestIntegration_ExpiredURL(t *testing.T) {
	srv, _ := setupTestServer(t)

	// 建立已過期的短網址
	past := time.Now().Add(-1 * time.Hour).Format(time.RFC3339)
	body := `{"original_url": "https://www.google.com", "expires_at": "` + past + `"}`

	// 直接用 service 建立（繞過 handler 的 expires_at 驗證）
	dbURL := os.Getenv("TEST_DATABASE_URL")
	sqlDB, _ := sql.Open("pgx", dbURL)
	defer sqlDB.Close()

	queries := db.New(sqlDB)
	expiresAt := time.Now().Add(-1 * time.Hour)
	created, err := queries.CreateURL(context.Background(), db.CreateURLParams{
		ShortCode:   "expire",
		OriginalUrl: "https://www.google.com",
		ExpiresAt:   sql.NullTime{Time: expiresAt, Valid: true},
	})
	if err != nil {
		t.Fatalf("failed to create url: %v", err)
	}
	_ = body

	resp, err := http.Get(srv.URL + "/" + created.ShortCode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusGone {
		t.Errorf("expected 410, got %d", resp.StatusCode)
	}
}
