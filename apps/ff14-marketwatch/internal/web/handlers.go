package web

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
)

// dashboardGetter is the subset of DashboardService used by WebHandler.
type dashboardGetter interface {
	Get(ctx context.Context, p service.DashboardParams) ([]service.DashboardItem, error)
}

// itemLister is the subset of ItemService used by WebHandler.
type itemLister interface {
	List(ctx context.Context, p service.ListParams) (*service.ListResult, error)
}

type WebHandler struct {
	items     itemLister
	dashboard dashboardGetter
}

func NewWebHandler(items *service.ItemService, dashboard *service.DashboardService) *WebHandler {
	return &WebHandler{items: items, dashboard: dashboard}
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
	params := parseItemsParams(r)

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	result, err := h.items.List(ctx, params)
	if err != nil {
		slog.Error("items service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	rows := toItemRows(result)
	nextCursor := ""
	if result.NextCursor.Valid {
		nextCursor = encodeCursorStr(result.NextCursor.Int64)
	}

	selectedJob := r.URL.Query().Get("job")

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := Items(rows, nextCursor, selectedJob).Render(r.Context(), w); err != nil {
		slog.Error("render items", "err", err)
	}
}

func (h *WebHandler) ItemsTableHTML(w http.ResponseWriter, r *http.Request) {
	params := parseItemsParams(r)

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	result, err := h.items.List(ctx, params)
	if err != nil {
		slog.Error("items table service error", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	rows := toItemRows(result)
	nextCursor := ""
	if result.NextCursor.Valid {
		nextCursor = encodeCursorStr(result.NextCursor.Int64)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := ItemsTable(rows, nextCursor).Render(r.Context(), w); err != nil {
		slog.Error("render items table", "err", err)
	}
}

func parseItemsParams(r *http.Request) service.ListParams {
	q := r.URL.Query()
	params := service.ListParams{Limit: 50}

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
	if v := q.Get("cursor"); v != "" {
		if id, err := decodeCursorStr(v); err == nil {
			params.Cursor = sql.NullInt64{Int64: id, Valid: true}
		}
	}
	return params
}

func toItemRows(result *service.ListResult) []ItemRow {
	rows := make([]ItemRow, 0, len(result.Items))
	for _, it := range result.Items {
		rows = append(rows, ItemRow{
			ID:     it.ID,
			NameTc: nullStringVal(it.NameTc),
			NameCn: it.NameCn,
			Level:  it.Level,
			Job:    it.Job,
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
