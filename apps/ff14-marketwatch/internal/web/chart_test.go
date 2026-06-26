package web

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
)

func makeSnap(price int32, hoursAgo float64) db.MarketSnapshot {
	t := time.Now().Add(-time.Duration(hoursAgo * float64(time.Hour)))
	var nq sql.NullInt32
	if price >= 0 {
		nq = sql.NullInt32{Int32: price, Valid: true}
	}
	return db.MarketSnapshot{FetchedAt: t, MinPriceNq: nq}
}

func TestBuildPriceChart_ZeroPoints(t *testing.T) {
	cv := buildPriceChart(nil)
	if cv.HasData {
		t.Error("expected HasData=false for 0 snapshots")
	}
}

func TestBuildPriceChart_OnePoint(t *testing.T) {
	cv := buildPriceChart([]db.MarketSnapshot{makeSnap(1000, 1)})
	if cv.HasData {
		t.Error("expected HasData=false for 1 snapshot")
	}
}

func TestBuildPriceChart_AllNullPrices(t *testing.T) {
	snaps := []db.MarketSnapshot{makeSnap(-1, 2), makeSnap(-1, 1)}
	cv := buildPriceChart(snaps)
	if cv.HasData {
		t.Error("expected HasData=false when all min_price_nq are null")
	}
}

func TestBuildPriceChart_OneValidOneNull(t *testing.T) {
	snaps := []db.MarketSnapshot{makeSnap(500, 2), makeSnap(-1, 1)}
	cv := buildPriceChart(snaps)
	if cv.HasData {
		t.Error("expected HasData=false when only 1 valid point")
	}
}

func TestBuildPriceChart_FlatLine(t *testing.T) {
	// All prices identical — should not divide by zero.
	snaps := []db.MarketSnapshot{makeSnap(1000, 3), makeSnap(1000, 2), makeSnap(1000, 1)}
	cv := buildPriceChart(snaps)
	if !cv.HasData {
		t.Fatal("expected HasData=true for 3 identical-price snapshots")
	}
	if cv.YMaxLbl != cv.YMinLbl {
		t.Errorf("flat line: expected YMaxLbl==YMinLbl, got %q vs %q", cv.YMaxLbl, cv.YMinLbl)
	}
	// All y values should be identical (mid-line).
	pairs := strings.Fields(cv.Polyline)
	if len(pairs) < 2 {
		t.Fatalf("expected at least 2 points in polyline, got %d", len(pairs))
	}
	var firstY float64
	for i, pair := range pairs {
		parts := strings.Split(pair, ",")
		if len(parts) != 2 {
			t.Fatalf("invalid point %q", pair)
		}
		y, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			t.Fatalf("invalid y at index %d: %v", i, err)
		}
		if i == 0 {
			firstY = y
		} else if y != firstY {
			t.Errorf("flat line: y values differ at index %d: %.1f vs %.1f", i, y, firstY)
		}
	}
}

func TestBuildPriceChart_NormalTwoPoints(t *testing.T) {
	snaps := []db.MarketSnapshot{makeSnap(1000, 2), makeSnap(2000, 1)}
	cv := buildPriceChart(snaps)
	if !cv.HasData {
		t.Fatal("expected HasData=true")
	}
	if cv.Polyline == "" {
		t.Error("expected non-empty Polyline")
	}
	pairs := strings.Fields(cv.Polyline)
	if len(pairs) != 2 {
		t.Errorf("expected 2 polyline points, got %d", len(pairs))
	}
	// Snap at hoursAgo=2 (price=1000) comes first in time sort; snap at hoursAgo=1
	// (price=2000) comes last. Lower price → larger SVG y; higher price → smaller y.
	firstY, err1 := strconv.ParseFloat(strings.Split(pairs[0], ",")[1], 64)
	lastY, err2 := strconv.ParseFloat(strings.Split(pairs[1], ",")[1], 64)
	if err1 != nil || err2 != nil {
		t.Fatalf("failed to parse y values: %v, %v", err1, err2)
	}
	// price 1000 (first) should sit lower in the chart (larger SVG y) than price 2000 (last).
	if firstY <= lastY {
		t.Errorf("lower price should have larger y: firstY=%.1f lastY=%.1f", firstY, lastY)
	}
}

func TestBuildPriceChart_NullPointsFiltered(t *testing.T) {
	// Mix of valid and null snapshots; only valid ones count.
	snaps := []db.MarketSnapshot{
		makeSnap(500, 5),
		makeSnap(-1, 4),  // null — skip
		makeSnap(1500, 3),
		makeSnap(-1, 2),  // null — skip
		makeSnap(1000, 1),
	}
	cv := buildPriceChart(snaps)
	if !cv.HasData {
		t.Fatal("expected HasData=true")
	}
	pairs := strings.Fields(cv.Polyline)
	if len(pairs) != 3 {
		t.Errorf("expected 3 valid points after filtering nulls, got %d", len(pairs))
	}
}

func TestBuildPriceChart_LargePrice(t *testing.T) {
	snaps := []db.MarketSnapshot{makeSnap(1_500_000, 2), makeSnap(2_000_000, 1)}
	cv := buildPriceChart(snaps)
	if !strings.Contains(cv.YMaxLbl, "M") {
		t.Errorf("expected M suffix for million price, got %q", cv.YMaxLbl)
	}
}

func TestBuildPriceChart_KiloPrice(t *testing.T) {
	snaps := []db.MarketSnapshot{makeSnap(5_000, 2), makeSnap(8_000, 1)}
	cv := buildPriceChart(snaps)
	if !strings.Contains(cv.YMaxLbl, "k") {
		t.Errorf("expected k suffix for kilo price, got %q", cv.YMaxLbl)
	}
}

func TestBuildPriceChart_ViewBoxDimensions(t *testing.T) {
	snaps := []db.MarketSnapshot{makeSnap(100, 2), makeSnap(200, 1)}
	cv := buildPriceChart(snaps)
	if cv.ViewBoxW != chartW || cv.ViewBoxH != chartH {
		t.Errorf("unexpected viewbox: %dx%d", cv.ViewBoxW, cv.ViewBoxH)
	}
}
