package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/apptypes"
)

type URLService interface {
	CreateURL(ctx context.Context, params apptypes.CreateURLParams) (*apptypes.CreateURLResult, error)
	GetURL(ctx context.Context, code string) (string, error)
	GetStats(ctx context.Context, code string) (*apptypes.StatsResult, error)
	GetTopURLs(ctx context.Context, limit int32) ([]apptypes.TopURLResult, error)
}

type Handler struct {
	svc URLService
}

func NewHandler(svc URLService) *Handler {
	return &Handler{svc: svc}
}

func writeError(w http.ResponseWriter, code string, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]string{
		"code":  code,
		"error": message,
	}); err != nil {
		slog.Error("failed to write error response", "error", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("failed to write json response", "error", err)
	}
}
