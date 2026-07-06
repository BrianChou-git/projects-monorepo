package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/apperrors"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
)

type ItemService struct {
	q *db.Queries
}

func NewItemService(q *db.Queries) *ItemService {
	return &ItemService{q: q}
}

type ListParams struct {
	Job          sql.NullString
	MinLevel     sql.NullInt32
	MaxLevel     sql.NullInt32
	Category     sql.NullString
	NameContains sql.NullString
	Limit        int32
	Cursor       sql.NullInt64
}

type ListResult struct {
	Items      []db.Item
	NextCursor sql.NullInt64
}

func (s *ItemService) List(ctx context.Context, p ListParams) (*ListResult, error) {
	if p.Limit < 1 || p.Limit > 200 {
		return nil, fmt.Errorf("%w: limit must be between 1 and 200", apperrors.ErrInvalidParam)
	}

	rows, err := s.q.ListItemsFiltered(ctx, db.ListItemsFilteredParams{
		Job:          p.Job,
		MinLevel:     p.MinLevel,
		MaxLevel:     p.MaxLevel,
		Category:     p.Category,
		NameContains: p.NameContains,
		AfterID:      p.Cursor,
		LimitPlusOne: p.Limit + 1,
	})
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}

	result := &ListResult{}
	if int32(len(rows)) > p.Limit {
		result.Items = rows[:p.Limit]
		result.NextCursor = sql.NullInt64{Int64: rows[p.Limit-1].ID, Valid: true}
	} else {
		result.Items = rows
	}
	return result, nil
}

type PagedParams struct {
	Job          sql.NullString
	MinLevel     sql.NullInt32
	MaxLevel     sql.NullInt32
	Category     sql.NullString
	NameContains sql.NullString
	Page         int32 // 1-based
	PageSize     int32 // 1-200
}

type PagedResult struct {
	Items      []db.Item
	TotalCount int64
	Page       int32
	TotalPages int32
}

func (s *ItemService) ListPaged(ctx context.Context, p PagedParams) (*PagedResult, error) {
	if p.PageSize < 1 || p.PageSize > 200 {
		return nil, fmt.Errorf("%w: page_size must be between 1 and 200", apperrors.ErrInvalidParam)
	}
	if p.Page < 1 {
		p.Page = 1
	}

	total, err := s.q.CountItemsFiltered(ctx, db.CountItemsFilteredParams{
		Job:          p.Job,
		MinLevel:     p.MinLevel,
		MaxLevel:     p.MaxLevel,
		Category:     p.Category,
		NameContains: p.NameContains,
	})
	if err != nil {
		return nil, fmt.Errorf("count items: %w", err)
	}

	totalPages := int32(1)
	if total > 0 {
		totalPages = int32((total + int64(p.PageSize) - 1) / int64(p.PageSize))
	}
	if p.Page > totalPages {
		p.Page = totalPages
	}

	offset := (p.Page - 1) * p.PageSize
	items, err := s.q.ListItemsPaged(ctx, db.ListItemsPagedParams{
		Job:          p.Job,
		MinLevel:     p.MinLevel,
		MaxLevel:     p.MaxLevel,
		Category:     p.Category,
		NameContains: p.NameContains,
		JobOrder:     wiki.CraftingJobsOrdered,
		PageOffset:   offset,
		PageLimit:    p.PageSize,
	})
	if err != nil {
		return nil, fmt.Errorf("list items paged: %w", err)
	}

	return &PagedResult{
		Items:      items,
		TotalCount: total,
		Page:       p.Page,
		TotalPages: totalPages,
	}, nil
}

type ItemDetail struct {
	Item         db.Item
	LatestMarket *db.LatestMarket
}

func (s *ItemService) Get(ctx context.Context, id int64, world string) (*ItemDetail, error) {
	item, err := s.q.GetItem(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get item: %w", err)
	}

	lm, err := s.q.GetLatestMarketForItem(ctx, db.GetLatestMarketForItemParams{
		ItemID:    id,
		WorldOrDc: world,
	})
	detail := &ItemDetail{Item: item}
	if err == nil {
		detail.LatestMarket = &lm
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("get latest market: %w", err)
	}
	return detail, nil
}

type ItemHistory struct {
	ItemID    int64
	WorldOrDc string
	Days      int32
	Snapshots []db.MarketSnapshot
}

func (s *ItemService) History(ctx context.Context, id int64, world string, days int32) (*ItemHistory, error) {
	_, err := s.q.GetItem(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperrors.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get item: %w", err)
	}

	snaps, err := s.q.ListMarketHistoryForItem(ctx, db.ListMarketHistoryForItemParams{
		ItemID:    id,
		WorldOrDc: world,
		Column3:   days,
	})
	if err != nil {
		return nil, fmt.Errorf("list market history: %w", err)
	}

	return &ItemHistory{
		ItemID:    id,
		WorldOrDc: world,
		Days:      days,
		Snapshots: snaps,
	}, nil
}
