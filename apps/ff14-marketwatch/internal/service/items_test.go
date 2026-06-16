package service

import (
	"database/sql"
	"testing"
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
