package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apperrors"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apptypes"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/shortcode"
)

const maxRetries = 5

type URLRepository interface {
	CreateURL(ctx context.Context, arg db.CreateURLParams) (db.Url, error)
	GetURLByCode(ctx context.Context, shortCode string) (db.Url, error)
	IncrementClickCount(ctx context.Context, shortCode string) error
	GetStats(ctx context.Context, shortCode string) (db.GetStatsRow, error)
	GetTopURLs(ctx context.Context, limit int32) ([]db.GetTopURLsRow, error)
}

type URLService struct {
	repo    URLRepository
	baseURL string
}

func NewURLService(repo URLRepository, baseURL string) *URLService {
	return &URLService{repo: repo, baseURL: baseURL}
}

func (s *URLService) CreateURL(ctx context.Context, params apptypes.CreateURLParams) (*apptypes.CreateURLResult, error) {
	code := params.CustomCode

	if code == "" {
		for range maxRetries {
			generated, err := shortcode.Generate()
			if err != nil {
				return nil, fmt.Errorf("failed to generate short code: %w", err)
			}
			_, err = s.repo.GetURLByCode(ctx, generated)
			if errors.Is(err, sql.ErrNoRows) {
				code = generated
				break
			}
			if err != nil {
				return nil, fmt.Errorf("database error: %w", err)
			}
		}
		if code == "" {
			return nil, apperrors.ErrMaxRetries
		}
	}

	var expiresAt sql.NullTime
	if params.ExpiresAt != nil {
		expiresAt = sql.NullTime{Time: *params.ExpiresAt, Valid: true}
	}

	_, err := s.repo.CreateURL(ctx, db.CreateURLParams{
		ShortCode:   code,
		OriginalUrl: params.OriginalURL,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create url: %w", err)
	}

	return &apptypes.CreateURLResult{
		ShortCode: code,
		ShortURL:  fmt.Sprintf("%s/%s", s.baseURL, code),
	}, nil
}

func (s *URLService) GetURL(ctx context.Context, code string) (string, error) {
	url, err := s.repo.GetURLByCode(ctx, code)
	if errors.Is(err, sql.ErrNoRows) {
		return "", apperrors.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("database error: %w", err)
	}

	if url.ExpiresAt.Valid && url.ExpiresAt.Time.Before(time.Now()) {
		return "", apperrors.ErrExpired
	}

	go func() {
		if err := s.repo.IncrementClickCount(context.Background(), code); err != nil {
			slog.Error("failed to increment click count", "code", code, "error", err)
		}
	}()

	return url.OriginalUrl, nil
}

func (s *URLService) GetStats(ctx context.Context, code string) (*apptypes.StatsResult, error) {
	row, err := s.repo.GetStats(ctx, code)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("database error: %w", err)
	}

	var expiresAt *time.Time
	if row.ExpiresAt.Valid {
		expiresAt = &row.ExpiresAt.Time
	}

	return &apptypes.StatsResult{
		ShortCode:   row.ShortCode,
		OriginalURL: row.OriginalUrl,
		ClickCount:  row.ClickCount,
		ExpiresAt:   expiresAt,
		CreatedAt:   row.CreatedAt,
	}, nil
}

func (s *URLService) GetTopURLs(ctx context.Context, limit int32) ([]apptypes.TopURLResult, error) {
	rows, err := s.repo.GetTopURLs(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("database error: %w", err)
	}

	results := make([]apptypes.TopURLResult, len(rows))
	for i, row := range rows {
		results[i] = apptypes.TopURLResult{
			ShortCode:   row.ShortCode,
			OriginalURL: row.OriginalUrl,
			ShortURL:    fmt.Sprintf("%s/%s", s.baseURL, row.ShortCode),
			ClickCount:  row.ClickCount,
			CreatedAt:   row.CreatedAt,
		}
	}
	return results, nil
}
