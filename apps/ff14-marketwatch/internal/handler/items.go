package handler

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/apperrors"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/go-chi/chi/v5"
)

type ItemsHandler struct {
	svc *service.ItemService
}

func NewItemsHandler(svc *service.ItemService) *ItemsHandler {
	return &ItemsHandler{svc: svc}
}

func (h *ItemsHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limitStr := q.Get("limit")
	limit := int32(50)
	if limitStr != "" {
		n, err := strconv.Atoi(limitStr)
		if err != nil || n < 1 || n > 200 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = int32(n)
	}

	var cursor sql.NullInt64
	if c := q.Get("cursor"); c != "" {
		id, err := decodeCursor(c)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid cursor")
			return
		}
		cursor = sql.NullInt64{Int64: id, Valid: true}
	}

	params := service.ListParams{
		Limit:  limit,
		Cursor: cursor,
	}

	if v := q.Get("job"); v != "" {
		params.Job = sql.NullString{String: v, Valid: true}
	}
	if v := q.Get("minLevel"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid minLevel")
			return
		}
		params.MinLevel = sql.NullInt32{Int32: int32(n), Valid: true}
	}
	if v := q.Get("maxLevel"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid maxLevel")
			return
		}
		params.MaxLevel = sql.NullInt32{Int32: int32(n), Valid: true}
	}
	if v := q.Get("category"); v != "" {
		params.Category = sql.NullString{String: v, Valid: true}
	}
	if v := q.Get("nameContains"); v != "" {
		params.NameContains = sql.NullString{String: v, Valid: true}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	result, err := h.svc.List(ctx, params)
	if err != nil {
		if errors.Is(err, apperrors.ErrInvalidParam) {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	type itemResponse struct {
		ID       int64          `json:"id"`
		NameCn   string         `json:"name_cn"`
		NameTc   sql.NullString `json:"name_tc"`
		NameEn   sql.NullString `json:"name_en"`
		Level    int32          `json:"level"`
		Job      string         `json:"job"`
		Category string         `json:"category"`
	}

	items := make([]itemResponse, 0, len(result.Items))
	for _, it := range result.Items {
		items = append(items, itemResponse{
			ID:       it.ID,
			NameCn:   it.NameCn,
			NameTc:   it.NameTc,
			NameEn:   it.NameEn,
			Level:    it.Level,
			Job:      it.Job,
			Category: it.Category,
		})
	}

	var nextCursor *string
	if result.NextCursor.Valid {
		s := encodeCursor(result.NextCursor.Int64)
		nextCursor = &s
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":          items,
		"next_cursor":    nextCursor,
		"total_returned": len(items),
	})
}

func (h *ItemsHandler) Get(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	world := r.URL.Query().Get("world")
	if world == "" {
		world = "陸行鳥"
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	detail, err := h.svc.Get(ctx, id, world)
	if errors.Is(err, apperrors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "item not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"item":          mapItem(detail.Item),
		"latest_market": mapLatestMarket(detail.LatestMarket),
	})
}

func (h *ItemsHandler) History(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid id")
		return
	}

	world := r.URL.Query().Get("world")
	if world == "" {
		world = "陸行鳥"
	}

	days := int32(7)
	if d := r.URL.Query().Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > 90 {
			writeError(w, http.StatusBadRequest, "invalid days")
			return
		}
		days = int32(n)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	history, err := h.svc.History(ctx, id, world, days)
	if errors.Is(err, apperrors.ErrNotFound) {
		writeError(w, http.StatusNotFound, "item not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	type snapshotResponse struct {
		MinPriceNq          sql.NullInt32  `json:"min_price_nq"`
		MinPriceHq          sql.NullInt32  `json:"min_price_hq"`
		RegularSaleVelocity sql.NullString `json:"regular_sale_velocity"`
		FetchedAt           time.Time      `json:"fetched_at"`
	}
	snaps := make([]snapshotResponse, 0, len(history.Snapshots))
	for _, s := range history.Snapshots {
		snaps = append(snaps, snapshotResponse{
			MinPriceNq:          s.MinPriceNq,
			MinPriceHq:          s.MinPriceHq,
			RegularSaleVelocity: s.RegularSaleVelocity,
			FetchedAt:           s.FetchedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"item_id":      history.ItemID,
		"world_or_dc":  history.WorldOrDc,
		"days":         history.Days,
		"snapshots":    snaps,
		"total":        len(snaps),
	})
}

type itemJSON struct {
	ID       int64          `json:"id"`
	NameCn   string         `json:"name_cn"`
	NameTc   sql.NullString `json:"name_tc"`
	NameEn   sql.NullString `json:"name_en"`
	Level    int32          `json:"level"`
	Job      string         `json:"job"`
	Category string         `json:"category"`
}

func mapItem(it db.Item) itemJSON {
	return itemJSON{
		ID:       it.ID,
		NameCn:   it.NameCn,
		NameTc:   it.NameTc,
		NameEn:   it.NameEn,
		Level:    it.Level,
		Job:      it.Job,
		Category: it.Category,
	}
}

type latestMarketJSON struct {
	WorldOrDc           string         `json:"world_or_dc"`
	MinPriceNq          sql.NullInt32  `json:"min_price_nq"`
	MinPriceHq          sql.NullInt32  `json:"min_price_hq"`
	CurrentAvgPrice     sql.NullString `json:"current_avg_price"`
	RegularSaleVelocity sql.NullString `json:"regular_sale_velocity"`
	UnitsForSale        sql.NullInt32  `json:"units_for_sale"`
	UnitsSold           sql.NullInt32  `json:"units_sold"`
	FetchedAt           time.Time      `json:"fetched_at"`
}

func mapLatestMarket(lm *db.LatestMarket) *latestMarketJSON {
	if lm == nil {
		return nil
	}
	return &latestMarketJSON{
		WorldOrDc:           lm.WorldOrDc,
		MinPriceNq:          lm.MinPriceNq,
		MinPriceHq:          lm.MinPriceHq,
		CurrentAvgPrice:     lm.CurrentAvgPrice,
		RegularSaleVelocity: lm.RegularSaleVelocity,
		UnitsForSale:        lm.UnitsForSale,
		UnitsSold:           lm.UnitsSold,
		FetchedAt:           lm.FetchedAt,
	}
}
