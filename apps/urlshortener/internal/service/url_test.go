package service_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apperrors"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apptypes"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/service"
)

func TestCreateURL_Success(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	result, err := svc.CreateURL(context.Background(), apptypes.CreateURLParams{
		OriginalURL: "https://www.google.com",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.ShortCode) != 6 {
		t.Errorf("expected short code length 6, got %d", len(result.ShortCode))
	}
	if result.ShortURL != "http://localhost:8080/"+result.ShortCode {
		t.Errorf("unexpected short url: %s", result.ShortURL)
	}
}

func TestCreateURL_CustomCode(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	result, err := svc.CreateURL(context.Background(), apptypes.CreateURLParams{
		OriginalURL: "https://www.google.com",
		CustomCode:  "custom",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ShortCode != "custom" {
		t.Errorf("expected custom, got %s", result.ShortCode)
	}
}

func TestCreateURL_WithExpiry(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	future := time.Now().Add(24 * time.Hour)
	result, err := svc.CreateURL(context.Background(), apptypes.CreateURLParams{
		OriginalURL: "https://www.google.com",
		ExpiresAt:   &future,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ShortCode == "" {
		t.Error("expected short code, got empty string")
	}
}

func TestGetURL_Success(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	created, _ := svc.CreateURL(context.Background(), apptypes.CreateURLParams{
		OriginalURL: "https://www.google.com",
	})

	originalURL, err := svc.GetURL(context.Background(), created.ShortCode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if originalURL != "https://www.google.com" {
		t.Errorf("expected https://www.google.com, got %s", originalURL)
	}
}

func TestGetURL_NotFound(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	_, err := svc.GetURL(context.Background(), "xxxxxx")
	if err != apperrors.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestGetURL_Expired(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	past := time.Now().Add(-1 * time.Hour)
	created, _ := svc.CreateURL(context.Background(), apptypes.CreateURLParams{
		OriginalURL: "https://www.google.com",
		ExpiresAt:   &past,
	})

	_, err := svc.GetURL(context.Background(), created.ShortCode)
	if err != apperrors.ErrExpired {
		t.Errorf("expected ErrExpired, got %v", err)
	}
}

func TestGetStats_Success(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	created, _ := svc.CreateURL(context.Background(), apptypes.CreateURLParams{
		OriginalURL: "https://www.google.com",
	})

	stats, err := svc.GetStats(context.Background(), created.ShortCode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stats.OriginalURL != "https://www.google.com" {
		t.Errorf("expected https://www.google.com, got %s", stats.OriginalURL)
	}
	if stats.ClickCount != 0 {
		t.Errorf("expected click count 0, got %d", stats.ClickCount)
	}
}

func TestGetStats_NotFound(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	_, err := svc.GetStats(context.Background(), "xxxxxx")
	if err != apperrors.ErrNotFound {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestGetTopURLs_Success(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	// 建立三個短網址
	for _, url := range []string{
		"https://www.google.com",
		"https://www.github.com",
		"https://www.youtube.com",
	} {
		_, err := svc.CreateURL(context.Background(), apptypes.CreateURLParams{
			OriginalURL: url,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	results, err := svc.GetTopURLs(context.Background(), 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Errorf("expected 3 results, got %d", len(results))
	}
	// 確認 short_url 格式正確
	for _, r := range results {
		if r.ShortURL != "http://localhost:8080/"+r.ShortCode {
			t.Errorf("unexpected short url: %s", r.ShortURL)
		}
	}
}

func TestGetTopURLs_Empty(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	results, err := svc.GetTopURLs(context.Background(), 10)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestGetTopURLs_LimitRespected(t *testing.T) {
	svc := service.NewURLService(newMockRepo(), "http://localhost:8080")

	// 建立 5 個短網址
	for i := range 5 {
		_, err := svc.CreateURL(context.Background(), apptypes.CreateURLParams{
			OriginalURL: fmt.Sprintf("https://example.com/%d", i),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	// 只取 3 個
	results, err := svc.GetTopURLs(context.Background(), 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Errorf("expected 3 results, got %d", len(results))
	}
}
