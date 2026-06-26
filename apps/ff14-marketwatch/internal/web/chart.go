package web

import (
	"fmt"
	"sort"
	"strings"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
)

const (
	chartW       = 600
	chartH       = 200
	chartPadL    = 48 // left padding for Y-axis labels
	chartPadR    = 8
	chartPadT    = 8
	chartPadB    = 24 // bottom padding for X-axis labels
	chartInnerW  = chartW - chartPadL - chartPadR
	chartInnerH  = chartH - chartPadT - chartPadB
)

// ChartPoint is a single SVG coordinate (SVG space, y-down).
type ChartPoint struct{ X, Y float64 }

// ChartView carries pre-computed values for the SVG template.
type ChartView struct {
	HasData  bool
	Polyline string // "x1,y1 x2,y2 ..." for <polyline points=...>
	YMaxLbl  string // y-axis top label (highest price)
	YMinLbl  string // y-axis bottom label (lowest price)
	XStart   string // leftmost date label
	XEnd     string // rightmost date label
	ViewBoxW int
	ViewBoxH int
}

// buildPriceChart converts a slice of market snapshots into a ChartView for
// server-side SVG rendering. The primary line is min_price_nq. Snapshots with
// null min_price_nq are skipped. Fewer than 2 valid points → HasData=false.
func buildPriceChart(snapshots []db.MarketSnapshot) ChartView {
	base := ChartView{ViewBoxW: chartW, ViewBoxH: chartH}

	// Sort by fetched_at ascending (service may already do this, but be safe).
	sorted := make([]db.MarketSnapshot, len(snapshots))
	copy(sorted, snapshots)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].FetchedAt.Before(sorted[j].FetchedAt)
	})

	// Collect valid points (non-null min_price_nq).
	type raw struct {
		price float64
		label string
	}
	var pts []raw
	for _, s := range sorted {
		if !s.MinPriceNq.Valid {
			continue
		}
		pts = append(pts, raw{
			price: float64(s.MinPriceNq.Int32),
			label: s.FetchedAt.Format("01/02"),
		})
	}

	if len(pts) < 2 {
		return base // HasData stays false
	}

	// Find price range.
	minP, maxP := pts[0].price, pts[0].price
	for _, p := range pts[1:] {
		if p.price < minP {
			minP = p.price
		}
		if p.price > maxP {
			maxP = p.price
		}
	}

	priceRange := maxP - minP
	// Guard flat line (all same price): map every point to vertical centre.
	yForPrice := func(price float64) float64 {
		if priceRange == 0 {
			return float64(chartPadT) + float64(chartInnerH)/2
		}
		// SVG y-axis is top-down, so higher price → smaller y.
		normalised := (price - minP) / priceRange
		return float64(chartPadT) + float64(chartInnerH)*(1-normalised)
	}

	// Build polyline points string.
	n := len(pts)
	svgPts := make([]string, n)
	for i, p := range pts {
		x := float64(chartPadL) + float64(i)*float64(chartInnerW)/float64(n-1)
		y := yForPrice(p.price)
		svgPts[i] = fmt.Sprintf("%.1f,%.1f", x, y)
	}

	return ChartView{
		HasData:  true,
		Polyline: strings.Join(svgPts, " "),
		YMaxLbl:  formatPrice(maxP),
		YMinLbl:  formatPrice(minP),
		XStart:   pts[0].label,
		XEnd:     pts[n-1].label,
		ViewBoxW: chartW,
		ViewBoxH: chartH,
	}
}

func formatPrice(p float64) string {
	if p >= 1_000_000 {
		return fmt.Sprintf("%.1fM", p/1_000_000)
	}
	if p >= 1_000 {
		return fmt.Sprintf("%.0fk", p/1_000)
	}
	return fmt.Sprintf("%.0f", p)
}
