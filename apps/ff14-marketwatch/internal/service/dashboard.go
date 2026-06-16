package service

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strconv"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
)

type DashboardService struct {
	q *db.Queries
}

func NewDashboardService(q *db.Queries) *DashboardService {
	return &DashboardService{q: q}
}

type DashboardParams struct {
	World string
	Job   sql.NullString
	Limit int32
}

type DashboardItem struct {
	db.GetDashboardRevenueRow
	RevenueNq  float64
	RevenueHq  float64
	RevenueMax float64
}

func (s *DashboardService) Get(ctx context.Context, p DashboardParams) ([]DashboardItem, error) {
	if p.Limit < 1 || p.Limit > 200 {
		p.Limit = 50
	}

	rows, err := s.q.GetDashboardRevenue(ctx, db.GetDashboardRevenueParams{
		WorldOrDc: p.World,
		Limit:     p.Limit,
		Job:       p.Job,
	})
	if err != nil {
		return nil, fmt.Errorf("get dashboard revenue: %w", err)
	}

	items := make([]DashboardItem, 0, len(rows))
	for _, row := range rows {
		nqVel := parseNullFloat(row.NqSaleVelocity)
		hqVel := parseNullFloat(row.HqSaleVelocity)
		nqPrice := float64(row.MinPriceNq.Int32)
		hqPrice := float64(row.MinPriceHq.Int32)

		revNq := nqPrice * nqVel
		revHq := hqPrice * hqVel
		revMax := math.Max(revNq, revHq)

		items = append(items, DashboardItem{
			GetDashboardRevenueRow: row,
			RevenueNq:              revNq,
			RevenueHq:              revHq,
			RevenueMax:             revMax,
		})
	}
	return items, nil
}

func parseNullFloat(s sql.NullString) float64 {
	if !s.Valid || s.String == "" {
		return 0
	}
	f, err := strconv.ParseFloat(s.String, 64)
	if err != nil {
		return 0
	}
	return f
}
