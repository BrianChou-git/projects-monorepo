package web

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/apperrors"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/go-chi/chi/v5"
)

// -- mock service implementations --

type mockDashSvc struct {
	items []service.DashboardItem
	err   error
}

func (m *mockDashSvc) Get(_ context.Context, _ service.DashboardParams) ([]service.DashboardItem, error) {
	return m.items, m.err
}

type mockItemSvc struct {
	result *service.ListResult
	err    error
}

func (m *mockItemSvc) List(_ context.Context, _ service.ListParams) (*service.ListResult, error) {
	return m.result, m.err
}

type mockItemDetailSvc struct {
	detail  *service.ItemDetail
	history *service.ItemHistory
	getErr  error
	histErr error
}

func (m *mockItemDetailSvc) Get(_ context.Context, _ int64, _ string) (*service.ItemDetail, error) {
	return m.detail, m.getErr
}

func (m *mockItemDetailSvc) History(_ context.Context, _ int64, _ string, _ int32) (*service.ItemHistory, error) {
	return m.history, m.histErr
}

type mockJobLister struct {
	jobs []db.ScrapeJob
	err  error
}

func (m *mockJobLister) ListJobs(_ context.Context, _ int32) ([]db.ScrapeJob, error) {
	return m.jobs, m.err
}

func newTestWebHandler(dashItems []service.DashboardItem, itemResult *service.ListResult) *WebHandler {
	return &WebHandler{
		dashboard:  &mockDashSvc{items: dashItems},
		items:      &mockItemSvc{result: itemResult},
		itemDetail: &mockItemDetailSvc{detail: &service.ItemDetail{Item: db.Item{}}, history: &service.ItemHistory{}},
		jobs:       &mockJobLister{},
	}
}

// -- handler HTTP smoke tests --

func TestDashboardHTML_200_ContainsDashboard(t *testing.T) {
	h := newTestWebHandler([]service.DashboardItem{
		{
			GetDashboardRevenueRow: db.GetDashboardRevenueRow{
				ID:     1,
				NameCn: "测试物品",
				NameTc: sql.NullString{String: "測試物品", Valid: true},
				Job:    "CRP",
				Level:  90,
			},
			RevenueMax: 12345,
		},
	}, &service.ListResult{})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.DashboardHTML(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Dashboard") {
		t.Errorf("body does not contain 'Dashboard'")
	}
	if !strings.Contains(body, "<html") {
		t.Errorf("expected full HTML page")
	}
}

func TestDashboardHTML_ServiceError_Returns500(t *testing.T) {
	h := &WebHandler{
		dashboard: &mockDashSvc{err: errors.New("db error")},
		items:     &mockItemSvc{result: &service.ListResult{}},
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.DashboardHTML(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestItemsHTML_200_ContainsItems(t *testing.T) {
	h := newTestWebHandler([]service.DashboardItem{}, &service.ListResult{
		Items: []db.Item{
			{ID: 1, NameCn: "测试物品", NameTc: sql.NullString{String: "測試物品", Valid: true}, Job: "CRP", Level: 90},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/items", nil)
	rec := httptest.NewRecorder()
	h.ItemsHTML(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Items") {
		t.Errorf("body does not contain 'Items'")
	}
	if !strings.Contains(body, "<html") {
		t.Errorf("expected full HTML page")
	}
}

func TestItemsHTML_ServiceError_Returns500(t *testing.T) {
	h := &WebHandler{
		dashboard: &mockDashSvc{},
		items:     &mockItemSvc{err: errors.New("db error")},
	}
	req := httptest.NewRequest(http.MethodGet, "/items", nil)
	rec := httptest.NewRecorder()
	h.ItemsHTML(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestItemsTableHTML_200_IsPartial(t *testing.T) {
	h := newTestWebHandler([]service.DashboardItem{}, &service.ListResult{
		Items: []db.Item{
			{ID: 1, NameCn: "测试物品", Job: "CRP", Level: 90},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/items/table?job=CRP", nil)
	rec := httptest.NewRecorder()
	h.ItemsTableHTML(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") {
		t.Errorf("partial response must not contain <html> tag")
	}
}

func TestItemsTableHTML_WithNextCursor(t *testing.T) {
	h := newTestWebHandler([]service.DashboardItem{}, &service.ListResult{
		Items:      []db.Item{{ID: 1, NameCn: "测试物品", Job: "BSM", Level: 80}},
		NextCursor: sql.NullInt64{Int64: 42, Valid: true},
	})

	req := httptest.NewRequest(http.MethodGet, "/items/table", nil)
	rec := httptest.NewRecorder()
	h.ItemsTableHTML(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, "下一頁") {
		t.Errorf("should show 下一頁 button when nextCursor is set")
	}
}

func TestItemsTableHTML_ServiceError_Returns500(t *testing.T) {
	h := &WebHandler{
		dashboard: &mockDashSvc{},
		items:     &mockItemSvc{err: errors.New("db error")},
	}
	req := httptest.NewRequest(http.MethodGet, "/items/table", nil)
	rec := httptest.NewRecorder()
	h.ItemsTableHTML(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

// -- templ component direct rendering tests --

func TestDashboardComponent_EmptyState(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	if err := Dashboard([]DashboardRow{}).Render(req.Context(), rec); err != nil {
		t.Fatalf("render error: %v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "尚無市場資料") {
		t.Errorf("empty dashboard should show placeholder text")
	}
}

func TestItemsTableComponent_WithNextCursor(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/items/table", nil)
	rec := httptest.NewRecorder()

	if err := ItemsTable([]ItemRow{{ID: 1, NameCn: "测试", Job: "BSM", Level: 80}}, "abc123").Render(req.Context(), rec); err != nil {
		t.Fatalf("render error: %v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "下一頁") {
		t.Errorf("should show 下一頁 button")
	}
	if !strings.Contains(body, "abc123") {
		t.Errorf("next cursor should appear in button URL")
	}
}

func TestItemsTableComponent_EmptyRows(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/items/table", nil)
	rec := httptest.NewRecorder()

	if err := ItemsTable([]ItemRow{}, "").Render(req.Context(), rec); err != nil {
		t.Fatalf("render error: %v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "沒有符合條件的物品") {
		t.Errorf("empty items table should show placeholder")
	}
}

func TestLayoutComponent_TitleAndStaticAssets(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	if err := Layout("TestTitle").Render(req.Context(), rec); err != nil {
		t.Fatalf("render error: %v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "TestTitle") {
		t.Errorf("layout should render the title")
	}
	if !strings.Contains(body, "/static/tailwind.css") {
		t.Errorf("layout should reference tailwind.css")
	}
	if !strings.Contains(body, "/static/htmx.min.js") {
		t.Errorf("layout should reference htmx.min.js")
	}
}

// -- M5b smoke tests: item detail + admin --

func newItemDetailRequest(id string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/items/"+id, nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestItemDetailHTML_200_ContainsNameAndSVG(t *testing.T) {
	detail := &service.ItemDetail{
		Item: db.Item{
			ID:     123,
			NameCn: "測試物品CN",
			NameTc: sql.NullString{String: "測試物品TC", Valid: true},
			NameEn: sql.NullString{String: "Test Item", Valid: true},
			Job:    "CRP",
			Level:  90,
		},
	}
	snaps := []db.MarketSnapshot{
		makeSnap(1000, 3),
		makeSnap(1200, 2),
		makeSnap(1100, 1),
	}
	h := &WebHandler{
		dashboard:  &mockDashSvc{},
		items:      &mockItemSvc{result: &service.ListResult{}},
		itemDetail: &mockItemDetailSvc{detail: detail, history: &service.ItemHistory{Snapshots: snaps}},
		jobs:       &mockJobLister{},
	}
	req := newItemDetailRequest("123")
	rec := httptest.NewRecorder()
	h.ItemDetailHTML(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "測試物品TC") {
		t.Errorf("body should contain TC name")
	}
	if !strings.Contains(body, "<svg") {
		t.Errorf("body should contain SVG chart")
	}
	if !strings.Contains(body, "<html") {
		t.Errorf("expected full HTML page")
	}
}

func TestItemDetailHTML_NotFound_Returns404(t *testing.T) {
	h := &WebHandler{
		dashboard:  &mockDashSvc{},
		items:      &mockItemSvc{result: &service.ListResult{}},
		itemDetail: &mockItemDetailSvc{getErr: apperrors.ErrNotFound},
		jobs:       &mockJobLister{},
	}
	req := newItemDetailRequest("999")
	rec := httptest.NewRecorder()
	h.ItemDetailHTML(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestAdminHTML_200_ContainsTokenInputAndButtons(t *testing.T) {
	h := &WebHandler{
		dashboard:  &mockDashSvc{},
		items:      &mockItemSvc{result: &service.ListResult{}},
		itemDetail: &mockItemDetailSvc{detail: &service.ItemDetail{Item: db.Item{}}, history: &service.ItemHistory{}},
		jobs:       &mockJobLister{},
	}
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	rec := httptest.NewRecorder()
	h.AdminHTML(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Admin") {
		t.Errorf("body should contain 'Admin'")
	}
	if !strings.Contains(body, "admin-token") {
		t.Errorf("body should contain token input")
	}
	if !strings.Contains(body, "Scrape Wiki") {
		t.Errorf("body should contain Scrape Wiki button")
	}
}

func TestAdminJobsTableHTML_200_IsPartialWithRows(t *testing.T) {
	now := time.Now()
	jobs := []db.ScrapeJob{
		{ID: 1, JobType: "scrape_wiki", Status: "done", StartedAt: now},
		{ID: 2, JobType: "scrape_prices", Status: "running", StartedAt: now},
	}
	h := &WebHandler{
		dashboard:  &mockDashSvc{},
		items:      &mockItemSvc{result: &service.ListResult{}},
		itemDetail: &mockItemDetailSvc{detail: &service.ItemDetail{Item: db.Item{}}, history: &service.ItemHistory{}},
		jobs:       &mockJobLister{jobs: jobs},
	}
	req := httptest.NewRequest(http.MethodGet, "/admin/jobs-table", nil)
	rec := httptest.NewRecorder()
	h.AdminJobsTableHTML(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") {
		t.Errorf("jobs-table partial must not contain <html>")
	}
	if !strings.Contains(body, "scrape_wiki") {
		t.Errorf("body should contain job type")
	}
}

// -- cursor helpers --

func TestCursorRoundtrip(t *testing.T) {
	enc := encodeCursorStr(999)
	id, err := decodeCursorStr(enc)
	if err != nil {
		t.Fatalf("decodeCursorStr error: %v", err)
	}
	if id != 999 {
		t.Errorf("expected 999, got %d", id)
	}
}

func TestDecodeCursorStr_Empty(t *testing.T) {
	id, err := decodeCursorStr("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != 0 {
		t.Errorf("expected 0, got %d", id)
	}
}

func TestDecodeCursorStr_Invalid(t *testing.T) {
	_, err := decodeCursorStr("!!!notbase64")
	if err == nil {
		t.Error("expected error for invalid cursor")
	}
}
