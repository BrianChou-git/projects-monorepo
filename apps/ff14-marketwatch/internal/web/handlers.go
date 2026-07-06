package web

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/apperrors"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
	"github.com/go-chi/chi/v5"
)

// dashboardGetter is the subset of DashboardService used by WebHandler.
type dashboardGetter interface {
	Get(ctx context.Context, p service.DashboardParams) ([]service.DashboardItem, error)
}

// itemLister is the subset of ItemService used by WebHandler for offset pagination.
type itemLister interface {
	ListPaged(ctx context.Context, p service.PagedParams) (*service.PagedResult, error)
}

// itemDetailService is the subset of ItemService used for item detail + history.
type itemDetailService interface {
	Get(ctx context.Context, id int64, world string) (*service.ItemDetail, error)
	History(ctx context.Context, id int64, world string, days int32) (*service.ItemHistory, error)
}

// jobLister is the subset of ScraperService used for the admin jobs table.
type jobLister interface {
	ListJobs(ctx context.Context, limit int32) ([]db.ScrapeJob, error)
}

type WebHandler struct {
	items      itemLister
	dashboard  dashboardGetter
	itemDetail itemDetailService
	jobs       jobLister
}

func NewWebHandler(
	items *service.ItemService,
	dashboard *service.DashboardService,
	itemDetail *service.ItemService,
	jobs *service.ScraperService,
) *WebHandler {
	return &WebHandler{
		items:      items,
		dashboard:  dashboard,
		itemDetail: itemDetail,
		jobs:       jobs,
	}
}

func (h *WebHandler) DashboardHTML(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	items, err := h.dashboard.Get(ctx, service.DashboardParams{
		World: "陸行鳥",
		Limit: 50,
	})
	if err != nil {
		slog.Error("dashboard service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	rows := make([]DashboardRow, 0, len(items))
	for _, it := range items {
		rows = append(rows, DashboardRow{
			ID:         it.ID,
			NameTc:     nullStringVal(it.NameTc),
			NameCn:     it.NameCn,
			Level:      it.Level,
			Job:        it.Job,
			JobNameTc:  wiki.JobNameTC(it.Job),
			MinPriceNq: it.MinPriceNq.Int32,
			MinPriceHq: it.MinPriceHq.Int32,
			RevenueMax: it.RevenueMax,
		})
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := Dashboard(rows).Render(r.Context(), w); err != nil {
		slog.Error("render dashboard", "err", err)
	}
}

func (h *WebHandler) ItemsHTML(w http.ResponseWriter, r *http.Request) {
	params, filterStr := parseItemsParams(r)

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	result, err := h.items.ListPaged(ctx, params)
	if err != nil {
		slog.Error("items service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	rows := toItemRows(result.Items)
	pageLinks := buildPageWindow(int(result.Page), int(result.TotalPages))
	selectedJob := r.URL.Query().Get("job")

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := Items(rows, pageLinks, filterStr, selectedJob).Render(r.Context(), w); err != nil {
		slog.Error("render items", "err", err)
	}
}

func (h *WebHandler) ItemsTableHTML(w http.ResponseWriter, r *http.Request) {
	params, filterStr := parseItemsParams(r)

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	result, err := h.items.ListPaged(ctx, params)
	if err != nil {
		slog.Error("items table service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	rows := toItemRows(result.Items)
	pageLinks := buildPageWindow(int(result.Page), int(result.TotalPages))

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := ItemsTable(rows, pageLinks, filterStr).Render(r.Context(), w); err != nil {
		slog.Error("render items table", "err", err)
	}
}

// parseItemsParams parses web items filter+page query params and returns
// PagedParams plus a filter query string (for embedding in pagination links).
func parseItemsParams(r *http.Request) (service.PagedParams, string) {
	q := r.URL.Query()
	params := service.PagedParams{PageSize: 50, Page: 1}

	if v := q.Get("job"); v != "" {
		params.Job = sql.NullString{String: v, Valid: true}
	}
	if v := q.Get("minLevel"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			params.MinLevel = sql.NullInt32{Int32: int32(n), Valid: true}
		}
	}
	if v := q.Get("maxLevel"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			params.MaxLevel = sql.NullInt32{Int32: int32(n), Valid: true}
		}
	}
	if v := q.Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			params.Page = int32(n)
		}
	}

	// Build filter string for pagination links (excludes page param).
	filterStr := buildFilterStr(params)
	return params, filterStr
}

// buildFilterStr encodes active filter params as a URL query fragment
// (no leading "?") suitable for appending page=N in pagination links.
func buildFilterStr(p service.PagedParams) string {
	vals := make([]string, 0, 4)
	if p.Job.Valid {
		vals = append(vals, "job="+p.Job.String)
	}
	if p.MinLevel.Valid {
		vals = append(vals, fmt.Sprintf("minLevel=%d", p.MinLevel.Int32))
	}
	if p.MaxLevel.Valid {
		vals = append(vals, fmt.Sprintf("maxLevel=%d", p.MaxLevel.Int32))
	}
	if p.Category.Valid {
		vals = append(vals, "category="+p.Category.String)
	}
	if p.NameContains.Valid {
		vals = append(vals, "nameContains="+p.NameContains.String)
	}
	result := ""
	for i, v := range vals {
		if i > 0 {
			result += "&"
		}
		result += v
	}
	return result
}

func toItemRows(items []db.Item) []ItemRow {
	rows := make([]ItemRow, 0, len(items))
	for _, it := range items {
		rows = append(rows, ItemRow{
			ID:        it.ID,
			NameTc:    nullStringVal(it.NameTc),
			NameCn:    it.NameCn,
			Level:     it.Level,
			Job:       it.Job,
			JobNameTc: wiki.JobNameTC(it.Job),
		})
	}
	return rows
}

func nullStringVal(s sql.NullString) string {
	if s.Valid {
		return s.String
	}
	return ""
}

// allWorlds is the ordered list for the world selector: DC aggregate first, then 8 worlds.
var allWorlds = append([]string{universalis.DataCenterChocobo}, universalis.ChocoboWorlds...)

func (h *WebHandler) ItemDetailHTML(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	world := r.URL.Query().Get("world")
	if world == "" {
		world = universalis.DataCenterChocobo
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	detail, err := h.itemDetail.Get(ctx, id, world)
	if errors.Is(err, apperrors.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.Error("item detail service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	hist, err := h.itemDetail.History(ctx, id, world, 7)
	if err != nil {
		slog.Error("item history service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	view := toItemDetailView(detail, world)
	chart := buildPriceChart(hist.Snapshots)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := ItemDetail(view, chart, allWorlds, world).Render(r.Context(), w); err != nil {
		slog.Error("render item detail", "err", err)
	}
}

func (h *WebHandler) ItemMarketHTML(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	world := r.URL.Query().Get("world")
	if world == "" {
		world = universalis.DataCenterChocobo
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	detail, err := h.itemDetail.Get(ctx, id, world)
	if errors.Is(err, apperrors.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.Error("item market service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	hist, err := h.itemDetail.History(ctx, id, world, 7)
	if err != nil {
		slog.Error("item history service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	market := toMarketView(detail, world)
	chart := buildPriceChart(hist.Snapshots)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := MarketPanel(market, chart).Render(r.Context(), w); err != nil {
		slog.Error("render market panel", "err", err)
	}
}

func (h *WebHandler) AdminHTML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := Admin().Render(r.Context(), w); err != nil {
		slog.Error("render admin", "err", err)
	}
}

func (h *WebHandler) AdminJobsTableHTML(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	jobs, err := h.jobs.ListJobs(ctx, 20)
	if err != nil {
		slog.Error("list jobs error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	rows := toJobRows(jobs)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := AdminJobsTable(rows).Render(r.Context(), w); err != nil {
		slog.Error("render admin jobs table", "err", err)
	}
}

func toItemDetailView(detail *service.ItemDetail, world string) ItemDetailView {
	v := ItemDetailView{
		ID:       detail.Item.ID,
		NameCn:   detail.Item.NameCn,
		NameEn:   nullStringVal(detail.Item.NameEn),
		Level:    detail.Item.Level,
		Job:      detail.Item.Job,
		JobName:  wiki.JobNameTC(detail.Item.Job),
		Category: detail.Item.Category,
		Market:   toMarketView(detail, world),
	}
	v.NameTc = nullStringVal(detail.Item.NameTc)
	if v.NameTc == "" {
		v.NameTc = detail.Item.NameCn
	}
	return v
}

func toMarketView(detail *service.ItemDetail, world string) MarketView {
	if detail.LatestMarket == nil {
		return MarketView{HasData: false, World: world}
	}
	lm := detail.LatestMarket
	stale := time.Since(lm.FetchedAt) > 2*time.Hour
	return MarketView{
		HasData:         true,
		World:           world,
		MinPriceNQ:      nullInt32Str(lm.MinPriceNq, "—"),
		MinPriceHQ:      nullInt32Str(lm.MinPriceHq, "—"),
		CurrentAvgPrice: nullStringDisplay(lm.CurrentAvgPrice, "—"),
		SaleVelocity:    nullStringDisplay(lm.RegularSaleVelocity, "—"),
		UnitsForSale:    nullInt32Str(lm.UnitsForSale, "—"),
		LastUpload:      nullTimeStr(lm.LastUploadTime, "—"),
		FetchedAt:       lm.FetchedAt.Format("2006-01-02 15:04"),
		Stale:           stale,
	}
}

// JobRow is a display-ready scrape job row for the admin table.
type JobRow struct {
	ID         int64
	JobType    string
	Status     string
	ItemsCount string
	Error      string
	StartedAt  string
	FinishedAt string
}

func toJobRows(jobs []db.ScrapeJob) []JobRow {
	rows := make([]JobRow, 0, len(jobs))
	for _, j := range jobs {
		rows = append(rows, JobRow{
			ID:         j.ID,
			JobType:    j.JobType,
			Status:     j.Status,
			ItemsCount: nullInt32Str(j.ItemsCount, "—"),
			Error:      nullStringVal(j.Error),
			StartedAt:  j.StartedAt.Format("01/02 15:04"),
			FinishedAt: nullTimeStr(j.FinishedAt, "—"),
		})
	}
	return rows
}

func nullInt32Str(n sql.NullInt32, fallback string) string {
	if !n.Valid {
		return fallback
	}
	return fmt.Sprintf("%d", n.Int32)
}

func nullStringDisplay(s sql.NullString, fallback string) string {
	if !s.Valid || s.String == "" {
		return fallback
	}
	return s.String
}

func nullTimeStr(t sql.NullTime, fallback string) string {
	if !t.Valid {
		return fallback
	}
	return t.Time.Format("2006-01-02 15:04")
}

type cursorPayload struct {
	ID int64 `json:"id"`
}

func encodeCursorStr(id int64) string {
	b, _ := json.Marshal(cursorPayload{ID: id})
	return base64.URLEncoding.EncodeToString(b)
}

func decodeCursorStr(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	b, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		return 0, fmt.Errorf("invalid cursor: %w", err)
	}
	var p cursorPayload
	if err := json.Unmarshal(b, &p); err != nil {
		return 0, fmt.Errorf("invalid cursor: %w", err)
	}
	return p.ID, nil
}
