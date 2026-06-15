//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/handler"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/go-chi/chi/v5"
)

func buildTestRouter(t *testing.T, queries *db.Queries) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	itemsH := handler.NewItemsHandler(service.NewItemService(queries))
	dashH := handler.NewDashboardHandler(service.NewDashboardService(queries))
	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/items", func(r chi.Router) {
			r.Get("/", itemsH.List)
			r.Get("/{id}", itemsH.Get)
			r.Get("/{id}/history", itemsH.History)
		})
		r.Get("/dashboard", dashH.Get)
	})
	return r
}

func seedTestItems(t *testing.T, q *db.Queries) {
	t.Helper()
	ctx := context.Background()
	items := []db.UpsertItemParams{
		{ID: 88001, NameCn: "木工品A", Level: 80, Job: "CRP", Category: "軍需品"},
		{ID: 88002, NameCn: "木工品B", Level: 85, Job: "CRP", Category: "軍需品"},
		{ID: 88003, NameCn: "鍛造品A", Level: 80, Job: "BSM", Category: "軍需品"},
		{ID: 88004, NameCn: "鍛造品B", Level: 90, Job: "BSM", Category: "軍需品"},
		{ID: 88005, NameCn: "烹調品A", Level: 80, Job: "CUL", Category: "軍需品"},
	}
	for _, p := range items {
		if err := q.UpsertItem(ctx, p); err != nil {
			t.Fatalf("seed item %d: %v", p.ID, err)
		}
	}
}

func seedTestSnapshots(t *testing.T, q *db.Queries) {
	t.Helper()
	ctx := context.Background()

	snapshots := []db.InsertMarketSnapshotParams{
		{
			ItemID: 88001, WorldOrDc: "陸行鳥",
			MinPriceNq:     sql.NullInt32{Int32: 1000, Valid: true},
			MinPriceHq:     sql.NullInt32{Int32: 1500, Valid: true},
			NqSaleVelocity: sql.NullString{String: "10.0000", Valid: true},
			HqSaleVelocity: sql.NullString{String: "5.0000", Valid: true},
		},
		{
			ItemID: 88002, WorldOrDc: "陸行鳥",
			MinPriceNq:     sql.NullInt32{Int32: 500, Valid: true},
			NqSaleVelocity: sql.NullString{String: "20.0000", Valid: true},
		},
		{
			ItemID: 88003, WorldOrDc: "陸行鳥",
			MinPriceNq:     sql.NullInt32{Int32: 2000, Valid: true},
			NqSaleVelocity: sql.NullString{String: "8.0000", Valid: true},
		},
	}
	for _, s := range snapshots {
		if err := q.InsertMarketSnapshot(ctx, s); err != nil {
			t.Fatalf("seed snapshot for item %d: %v", s.ItemID, err)
		}
	}
}

func TestAPIItems_List(t *testing.T) {
	_, q := setupTestDB(t)
	seedTestItems(t, q)

	srv := httptest.NewServer(buildTestRouter(t, q))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/items?limit=3")
	if err != nil {
		t.Fatalf("GET /api/v1/items: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var body struct {
		Items         []map[string]any `json:"items"`
		NextCursor    *string          `json:"next_cursor"`
		TotalReturned int              `json:"total_returned"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Items) != 3 {
		t.Errorf("len(items) = %d, want 3", len(body.Items))
	}
	if body.TotalReturned != 3 {
		t.Errorf("total_returned = %d, want 3", body.TotalReturned)
	}
	if body.NextCursor == nil {
		t.Error("expected next_cursor to be non-nil (there are more items)")
	}
}

func TestAPIItems_List_FilterJob(t *testing.T) {
	_, q := setupTestDB(t)
	seedTestItems(t, q)

	srv := httptest.NewServer(buildTestRouter(t, q))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/items?job=CRP&limit=10")
	if err != nil {
		t.Fatalf("GET /api/v1/items: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	for _, item := range body.Items {
		if item["job"] != "CRP" {
			t.Errorf("expected job=CRP, got %v", item["job"])
		}
	}
	if len(body.Items) != 2 {
		t.Errorf("expected 2 CRP items, got %d", len(body.Items))
	}
}

func TestAPIItems_List_Pagination(t *testing.T) {
	_, q := setupTestDB(t)
	seedTestItems(t, q)

	srv := httptest.NewServer(buildTestRouter(t, q))
	defer srv.Close()

	// page 1
	resp1, err := http.Get(srv.URL + "/api/v1/items?limit=2")
	if err != nil {
		t.Fatalf("page1 GET: %v", err)
	}
	defer resp1.Body.Close()

	var page1 struct {
		Items      []map[string]any `json:"items"`
		NextCursor *string          `json:"next_cursor"`
	}
	if err := json.NewDecoder(resp1.Body).Decode(&page1); err != nil {
		t.Fatalf("decode page1: %v", err)
	}
	if len(page1.Items) != 2 {
		t.Fatalf("page1 items = %d, want 2", len(page1.Items))
	}
	if page1.NextCursor == nil {
		t.Fatal("expected next_cursor from page1")
	}

	// page 2
	resp2, err := http.Get(srv.URL + "/api/v1/items?limit=2&cursor=" + *page1.NextCursor)
	if err != nil {
		t.Fatalf("page2 GET: %v", err)
	}
	defer resp2.Body.Close()

	var page2 struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&page2); err != nil {
		t.Fatalf("decode page2: %v", err)
	}
	if len(page2.Items) == 0 {
		t.Error("expected items on page2")
	}

	// no overlap between page1 and page2
	p1IDs := map[any]bool{}
	for _, it := range page1.Items {
		p1IDs[it["id"]] = true
	}
	for _, it := range page2.Items {
		if p1IDs[it["id"]] {
			t.Errorf("item %v appeared in both pages", it["id"])
		}
	}
}

func TestAPIItems_Get_NotFound(t *testing.T) {
	_, q := setupTestDB(t)
	srv := httptest.NewServer(buildTestRouter(t, q))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/items/99999999")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
	var body map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body["error"] != "item not found" {
		t.Errorf("error = %q, want 'item not found'", body["error"])
	}
}

func TestAPIItems_Get_WithMarket(t *testing.T) {
	_, q := setupTestDB(t)
	seedTestItems(t, q)
	seedTestSnapshots(t, q)

	srv := httptest.NewServer(buildTestRouter(t, q))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/items/88001?world=陸行鳥")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		Item         map[string]any `json:"item"`
		LatestMarket map[string]any `json:"latest_market"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Item == nil {
		t.Error("expected item field")
	}
	if body.LatestMarket == nil {
		t.Error("expected latest_market field (we seeded a snapshot)")
	}
}

func TestAPIItems_History(t *testing.T) {
	_, q := setupTestDB(t)
	seedTestItems(t, q)

	ctx := context.Background()
	// insert two historical snapshots
	for i := 0; i < 2; i++ {
		if err := q.InsertMarketSnapshot(ctx, db.InsertMarketSnapshotParams{
			ItemID:     88001,
			WorldOrDc:  "陸行鳥",
			MinPriceNq: sql.NullInt32{Int32: int32(1000 + i*100), Valid: true},
		}); err != nil {
			t.Fatalf("insert snapshot %d: %v", i, err)
		}
		time.Sleep(5 * time.Millisecond)
	}

	srv := httptest.NewServer(buildTestRouter(t, q))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/items/88001/history?days=7")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		ItemID    float64          `json:"item_id"`
		WorldOrDc string           `json:"world_or_dc"`
		Days      float64          `json:"days"`
		Snapshots []map[string]any `json:"snapshots"`
		Total     int              `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.ItemID != 88001 {
		t.Errorf("item_id = %v, want 88001", body.ItemID)
	}
	if body.WorldOrDc != "陸行鳥" {
		t.Errorf("world_or_dc = %q, want 陸行鳥", body.WorldOrDc)
	}
	if body.Total < 2 {
		t.Errorf("total = %d, want >= 2", body.Total)
	}
}

func TestAPIDashboard(t *testing.T) {
	_, q := setupTestDB(t)
	seedTestItems(t, q)
	seedTestSnapshots(t, q)

	srv := httptest.NewServer(buildTestRouter(t, q))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/dashboard?limit=10")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var body struct {
		WorldOrDc string           `json:"world_or_dc"`
		Items     []map[string]any `json:"items"`
		Total     int              `json:"total"`
		Notes     string           `json:"notes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.WorldOrDc != "陸行鳥" {
		t.Errorf("world_or_dc = %q, want 陸行鳥", body.WorldOrDc)
	}
	if len(body.Items) == 0 {
		t.Error("expected at least one item with market data")
	}
	if body.Notes == "" {
		t.Error("expected notes field to explain revenue vs ROI")
	}
	for _, it := range body.Items {
		if _, ok := it["revenue_nq"]; !ok {
			t.Errorf("item missing revenue_nq: %v", it)
		}
		if _, ok := it["revenue_hq"]; !ok {
			t.Errorf("item missing revenue_hq: %v", it)
		}
		if _, ok := it["revenue_max"]; !ok {
			t.Errorf("item missing revenue_max: %v", it)
		}
		if _, ok := it["job_name_tc"]; !ok {
			t.Errorf("item missing job_name_tc: %v", it)
		}
	}
	// verify ordering: first item should have highest revenue_max
	if len(body.Items) >= 2 {
		first := body.Items[0]["revenue_max"].(float64)
		second := body.Items[1]["revenue_max"].(float64)
		if first < second {
			t.Errorf("items not sorted by revenue_max DESC: first=%v, second=%v", first, second)
		}
	}
}
