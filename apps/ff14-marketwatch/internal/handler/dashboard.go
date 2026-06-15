package handler

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
)

type DashboardHandler struct {
	svc *service.DashboardService
}

func NewDashboardHandler(svc *service.DashboardService) *DashboardHandler {
	return &DashboardHandler{svc: svc}
}

func (h *DashboardHandler) Get(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	world := q.Get("world")
	if world == "" {
		world = "陸行鳥"
	}

	limit := int32(50)
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = int32(n)
	}

	params := service.DashboardParams{
		World: world,
		Limit: limit,
	}
	if v := q.Get("job"); v != "" {
		params.Job = sql.NullString{String: v, Valid: true}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	items, err := h.svc.Get(ctx, params)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	type dashboardItemResponse struct {
		ID             int64          `json:"id"`
		NameTc         sql.NullString `json:"name_tc"`
		NameCn         string         `json:"name_cn"`
		Level          int32          `json:"level"`
		Job            string         `json:"job"`
		JobNameTc      string         `json:"job_name_tc"`
		MinPriceNq     sql.NullInt32  `json:"min_price_nq"`
		MinPriceHq     sql.NullInt32  `json:"min_price_hq"`
		NqSaleVelocity sql.NullString `json:"nq_sale_velocity"`
		HqSaleVelocity sql.NullString `json:"hq_sale_velocity"`
		RevenueNq      float64        `json:"revenue_nq"`
		RevenueHq      float64        `json:"revenue_hq"`
		RevenueMax     float64        `json:"revenue_max"`
	}

	responseItems := make([]dashboardItemResponse, 0, len(items))
	for _, it := range items {
		responseItems = append(responseItems, dashboardItemResponse{
			ID:             it.ID,
			NameTc:         it.NameTc,
			NameCn:         it.NameCn,
			Level:          it.Level,
			Job:            it.Job,
			JobNameTc:      wiki.JobNameTC(it.Job),
			MinPriceNq:     it.MinPriceNq,
			MinPriceHq:     it.MinPriceHq,
			NqSaleVelocity: it.NqSaleVelocity,
			HqSaleVelocity: it.HqSaleVelocity,
			RevenueNq:      it.RevenueNq,
			RevenueHq:      it.RevenueHq,
			RevenueMax:     it.RevenueMax,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"world_or_dc":   world,
		"items":         responseItems,
		"total":         len(responseItems),
		"calculated_at": time.Now().UTC(),
		"notes":         "revenue 為售價 × 銷量的單日營業額，未扣除製作成本。v1.x 預計加入 Recipe + 素材成本以計算真實 ROI。",
	})
}
