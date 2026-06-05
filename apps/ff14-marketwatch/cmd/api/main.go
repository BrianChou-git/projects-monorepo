package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/config"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"golang.org/x/time/rate"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "err", err)
		os.Exit(1)
	}

	hc := httpclient.New(httpclient.Config{
		UserAgent: cfg.UniversalisUserAgent,
		RateLimit: rate.Limit(cfg.UniversalisRPS),
		Burst:     cfg.UniversalisBurst,
	})
	uc := universalis.NewWithBaseURL(hc, cfg.UniversalisBaseURL)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /api/v1/debug/universalis", debugUniversalisHandler(uc))

	slog.Info("starting ff14-marketwatch", "port", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		slog.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// debugUniversalisHandler is a temporary M1 endpoint for manual verification.
// GET /api/v1/debug/universalis?world=陸行鳥&ids=5057,5058
// It will be superseded by proper dashboard endpoints in M3.
func debugUniversalisHandler(uc *universalis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		world := r.URL.Query().Get("world")
		if world == "" {
			world = universalis.DataCenterChocobo
		}

		idsParam := r.URL.Query().Get("ids")
		if idsParam == "" {
			http.Error(w, `{"error":"ids query param required, e.g. ?ids=5057,5058"}`, http.StatusBadRequest)
			return
		}

		var itemIDs []int
		for _, s := range strings.Split(idsParam, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			id, err := strconv.Atoi(s)
			if err != nil {
				http.Error(w, `{"error":"invalid item id: `+s+`"}`, http.StatusBadRequest)
				return
			}
			itemIDs = append(itemIDs, id)
		}
		if len(itemIDs) == 0 {
			http.Error(w, `{"error":"no valid ids"}`, http.StatusBadRequest)
			return
		}

		results, err := uc.FetchMulti(r.Context(), world, itemIDs)
		if err != nil {
			slog.Error("debug universalis fetch failed", "err", err, "world", world, "ids", itemIDs)
			http.Error(w, `{"error":"upstream fetch failed"}`, http.StatusBadGateway)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(results); err != nil {
			slog.Error("debug universalis encode failed", "err", err)
		}
	}
}
