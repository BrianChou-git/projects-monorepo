package handler

import (
	"database/sql"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
)

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	writeJSON(w, 200, map[string]string{"key": "value"})
	if w.Code != 200 {
		t.Errorf("code = %d, want 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
}

func TestWriteError_format(t *testing.T) {
	w := httptest.NewRecorder()
	writeError(w, 400, "bad request")
	if w.Code != 400 {
		t.Errorf("code = %d, want 400", w.Code)
	}
}

func TestMapItem(t *testing.T) {
	it := db.Item{
		ID:       1,
		NameCn:   "CN",
		NameTc:   sql.NullString{String: "TC", Valid: true},
		NameEn:   sql.NullString{String: "EN", Valid: true},
		Level:    80,
		Job:      "CRP",
		Category: "軍需品",
	}
	got := mapItem(it)
	if got.ID != 1 || got.NameCn != "CN" || got.Level != 80 || got.Job != "CRP" {
		t.Errorf("mapItem mismatch: %+v", got)
	}
}

func TestMapLatestMarket_nil(t *testing.T) {
	if mapLatestMarket(nil) != nil {
		t.Error("expected nil for nil input")
	}
}

func TestMapLatestMarket_nonNil(t *testing.T) {
	lm := &db.LatestMarket{
		WorldOrDc:  "陸行鳥",
		MinPriceNq: sql.NullInt32{Int32: 100, Valid: true},
		FetchedAt:  time.Now(),
	}
	got := mapLatestMarket(lm)
	if got == nil {
		t.Fatal("expected non-nil")
	}
	if got.WorldOrDc != "陸行鳥" {
		t.Errorf("WorldOrDc = %q, want 陸行鳥", got.WorldOrDc)
	}
	if !got.MinPriceNq.Valid || got.MinPriceNq.Int32 != 100 {
		t.Errorf("MinPriceNq = %v, want {100 true}", got.MinPriceNq)
	}
}
