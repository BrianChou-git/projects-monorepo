package service_test

import (
	"context"
	"database/sql"
	"sort"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/db"
)

type mockRepo struct {
	urls map[string]db.Url
}

func newMockRepo() *mockRepo {
	return &mockRepo{urls: make(map[string]db.Url)}
}

func (m *mockRepo) CreateURL(ctx context.Context, arg db.CreateURLParams) (db.Url, error) {
	url := db.Url{
		ShortCode:   arg.ShortCode,
		OriginalUrl: arg.OriginalUrl,
		ClickCount:  0,
		ExpiresAt:   arg.ExpiresAt,
		CreatedAt:   time.Now(),
	}
	m.urls[arg.ShortCode] = url
	return url, nil
}

func (m *mockRepo) GetURLByCode(ctx context.Context, shortCode string) (db.Url, error) {
	url, ok := m.urls[shortCode]
	if !ok {
		return db.Url{}, sql.ErrNoRows
	}
	return url, nil
}

func (m *mockRepo) IncrementClickCount(ctx context.Context, shortCode string) error {
	if url, ok := m.urls[shortCode]; ok {
		url.ClickCount++
		m.urls[shortCode] = url
	}
	return nil
}

func (m *mockRepo) GetStats(ctx context.Context, shortCode string) (db.GetStatsRow, error) {
	url, ok := m.urls[shortCode]
	if !ok {
		return db.GetStatsRow{}, sql.ErrNoRows
	}
	return db.GetStatsRow{
		ShortCode:   url.ShortCode,
		OriginalUrl: url.OriginalUrl,
		ClickCount:  url.ClickCount,
		ExpiresAt:   url.ExpiresAt,
		CreatedAt:   url.CreatedAt,
	}, nil
}

func (m *mockRepo) GetTopURLs(ctx context.Context, limit int32) ([]db.GetTopURLsRow, error) {
	var results []db.GetTopURLsRow
	for _, url := range m.urls {
		results = append(results, db.GetTopURLsRow{
			ShortCode:   url.ShortCode,
			OriginalUrl: url.OriginalUrl,
			ClickCount:  url.ClickCount,
			CreatedAt:   url.CreatedAt,
		})
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].ClickCount > results[j].ClickCount
	})
	if int(limit) < len(results) {
		results = results[:limit]
	}
	return results, nil
}
