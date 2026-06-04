package handler_test

import (
	"context"
	"errors"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apptypes"
)

type mockService struct {
	createURLFn  func(ctx context.Context, params apptypes.CreateURLParams) (*apptypes.CreateURLResult, error)
	getURLFn     func(ctx context.Context, code string) (string, error)
	getStatsFn   func(ctx context.Context, code string) (*apptypes.StatsResult, error)
	getTopURLsFn func(ctx context.Context, limit int32) ([]apptypes.TopURLResult, error)
}

func (m *mockService) CreateURL(ctx context.Context, params apptypes.CreateURLParams) (*apptypes.CreateURLResult, error) {
	if m.createURLFn != nil {
		return m.createURLFn(ctx, params)
	}
	return nil, errors.New("not implemented")
}

func (m *mockService) GetURL(ctx context.Context, code string) (string, error) {
	if m.getURLFn != nil {
		return m.getURLFn(ctx, code)
	}
	return "", errors.New("not implemented")
}

func (m *mockService) GetStats(ctx context.Context, code string) (*apptypes.StatsResult, error) {
	if m.getStatsFn != nil {
		return m.getStatsFn(ctx, code)
	}
	return nil, errors.New("not implemented")
}

func (m *mockService) GetTopURLs(ctx context.Context, limit int32) ([]apptypes.TopURLResult, error) {
	if m.getTopURLsFn != nil {
		return m.getTopURLsFn(ctx, limit)
	}
	return nil, errors.New("not implemented")
}
