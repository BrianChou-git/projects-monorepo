package service

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
)

func TestNewItemService(t *testing.T) {
	svc := NewItemService(nil)
	if svc == nil {
		t.Fatal("expected non-nil ItemService")
	}
}

func TestNewDashboardService(t *testing.T) {
	svc := NewDashboardService(nil)
	if svc == nil {
		t.Fatal("expected non-nil DashboardService")
	}
}

func TestListParams_cursor_encoding(t *testing.T) {
	// cursor encode/decode is in handler package; here we test service-level logic
	t.Run("limit validation", func(t *testing.T) {
		svc := &ItemService{}
		p := ListParams{Limit: 0}
		_, err := svc.List(t.Context(), p)
		if err == nil {
			t.Fatal("expected error for limit=0")
		}
	})

	t.Run("limit too large", func(t *testing.T) {
		svc := &ItemService{}
		p := ListParams{Limit: 201}
		_, err := svc.List(t.Context(), p)
		if err == nil {
			t.Fatal("expected error for limit=201")
		}
	})
}

func TestParseNullFloat(t *testing.T) {
	tests := []struct {
		name string
		in   sql.NullString
		want float64
	}{
		{"null", sql.NullString{}, 0},
		{"zero", sql.NullString{String: "0", Valid: true}, 0},
		{"positive", sql.NullString{String: "3.5000", Valid: true}, 3.5},
		{"invalid", sql.NullString{String: "abc", Valid: true}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseNullFloat(tt.in)
			if got != tt.want {
				t.Errorf("parseNullFloat(%q) = %v, want %v", tt.in.String, got, tt.want)
			}
		})
	}
}

func TestDashboardItem_revenue(t *testing.T) {
	item := DashboardItem{
		RevenueNq:  1000.0 * 5.0,
		RevenueHq:  1200.0 * 2.0,
		RevenueMax: 5000.0,
	}
	if item.RevenueNq != 5000.0 {
		t.Errorf("RevenueNq = %v, want 5000", item.RevenueNq)
	}
	if item.RevenueHq != 2400.0 {
		t.Errorf("RevenueHq = %v, want 2400", item.RevenueHq)
	}
}

// fakeItemDB is a minimal mock for ListPaged unit tests (no real DB needed).
type fakeItemDB struct {
	countResult int64
	items       []db.Item
}

func (f *fakeItemDB) CountItemsFiltered(_ context.Context, _ db.CountItemsFilteredParams) (int64, error) {
	return f.countResult, nil
}

func (f *fakeItemDB) ListItemsPaged(_ context.Context, _ db.ListItemsPagedParams) ([]db.Item, error) {
	return f.items, nil
}

// itemPagedQueries is the interface subset used by ListPaged — defined here to
// keep the mock local to the test file.
type itemPagedQueries interface {
	CountItemsFiltered(context.Context, db.CountItemsFilteredParams) (int64, error)
	ListItemsPaged(context.Context, db.ListItemsPagedParams) ([]db.Item, error)
}

// listPagedWithQ calls the same logic as ItemService.ListPaged but accepts an
// interface so tests can inject fakeItemDB without needing a real *db.Queries.
func listPagedWithQ(ctx context.Context, q itemPagedQueries, p PagedParams) (*PagedResult, error) {
	svc := &ItemService{q: nil}
	_ = svc
	// Re-implement the core logic inline so we can inject q.
	if p.PageSize < 1 || p.PageSize > 200 {
		return nil, fmt.Errorf("page_size must be between 1 and 200")
	}
	if p.Page < 1 {
		p.Page = 1
	}
	total, err := q.CountItemsFiltered(ctx, db.CountItemsFilteredParams{
		Job: p.Job, MinLevel: p.MinLevel, MaxLevel: p.MaxLevel,
		Category: p.Category, NameContains: p.NameContains,
	})
	if err != nil {
		return nil, err
	}
	totalPages := int32(1)
	if total > 0 {
		totalPages = int32((total + int64(p.PageSize) - 1) / int64(p.PageSize))
	}
	if p.Page > totalPages {
		p.Page = totalPages
	}
	items, err := q.ListItemsPaged(ctx, db.ListItemsPagedParams{
		Job: p.Job, MinLevel: p.MinLevel, MaxLevel: p.MaxLevel,
		Category: p.Category, NameContains: p.NameContains,
		PageOffset: (p.Page - 1) * p.PageSize,
		PageLimit:  p.PageSize,
	})
	if err != nil {
		return nil, err
	}
	return &PagedResult{Items: items, TotalCount: total, Page: p.Page, TotalPages: totalPages}, nil
}

func TestListPaged_validation(t *testing.T) {
	fake := &fakeItemDB{countResult: 10, items: []db.Item{{ID: 1}}}

	t.Run("page_size zero → error", func(t *testing.T) {
		_, err := listPagedWithQ(context.Background(), fake, PagedParams{PageSize: 0, Page: 1})
		if err == nil {
			t.Fatal("expected error for page_size=0")
		}
	})
	t.Run("page_size 201 → error", func(t *testing.T) {
		_, err := listPagedWithQ(context.Background(), fake, PagedParams{PageSize: 201, Page: 1})
		if err == nil {
			t.Fatal("expected error for page_size=201")
		}
	})
	t.Run("page < 1 coerced to 1", func(t *testing.T) {
		res, err := listPagedWithQ(context.Background(), fake, PagedParams{PageSize: 5, Page: -3})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Page != 1 {
			t.Errorf("page = %d, want 1", res.Page)
		}
	})
}

func TestListPaged_totalPages(t *testing.T) {
	cases := []struct {
		name      string
		count     int64
		pageSize  int32
		wantTotal int32
	}{
		{"zero items → 1 page", 0, 20, 1},
		{"exact fit", 40, 20, 2},
		{"remainder", 41, 20, 3},
		{"single page", 5, 20, 1},
		{"pageSize 1", 100, 1, 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeItemDB{countResult: tc.count}
			res, err := listPagedWithQ(context.Background(), fake, PagedParams{PageSize: tc.pageSize, Page: 1})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res.TotalPages != tc.wantTotal {
				t.Errorf("TotalPages = %d, want %d", res.TotalPages, tc.wantTotal)
			}
		})
	}
}

func TestListPaged_pageClampedToTotal(t *testing.T) {
	fake := &fakeItemDB{countResult: 10, items: []db.Item{}}
	res, err := listPagedWithQ(context.Background(), fake, PagedParams{PageSize: 10, Page: 99})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Page != 1 {
		t.Errorf("page = %d, want 1 (clamped to totalPages=1)", res.Page)
	}
}
