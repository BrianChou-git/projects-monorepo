package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/config"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"golang.org/x/time/rate"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "err", err)
		os.Exit(1)
	}

	// pgx pool
	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to create pgx pool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(context.Background()); err != nil {
		slog.Error("failed to ping database", "err", err)
		os.Exit(1)
	}
	slog.Info("database connected")

	// run migrations (embedded goose)
	sqlDB := stdlib.OpenDBFromPool(pool)
	if err := runMigrations(sqlDB); err != nil {
		slog.Error("migration failed", "err", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")

	queries := db.New(sqlDB)

	// HTTP clients
	hc := httpclient.New(httpclient.Config{
		UserAgent: cfg.UniversalisUserAgent,
		RateLimit: rate.Limit(cfg.UniversalisRPS),
		Burst:     cfg.UniversalisBurst,
	})
	uc := universalis.NewWithBaseURL(hc, cfg.UniversalisBaseURL)

	whc := httpclient.New(httpclient.Config{
		UserAgent:    cfg.WikiUserAgent,
		RateLimit:    rate.Limit(cfg.WikiRPS),
		Burst:        1,
		DisableHTTP2: true,
	})
	wc := wiki.New(whc, cfg.WikiBaseURL)

	// separate httpclient for translation CSV to avoid interfering with wiki rate limit
	thc := httpclient.New(httpclient.Config{
		UserAgent: cfg.UniversalisUserAgent,
		RateLimit: rate.Limit(5),
		Burst:     2,
	})
	tf := translation.NewFetcher(thc)

	mux := http.NewServeMux()

	// existing M1/M2 debug endpoints (kept until M3b)
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /api/v1/debug/universalis", debugUniversalisHandler(uc))
	mux.HandleFunc("GET /api/v1/debug/wiki", debugWikiHandler(wc))

	// M3a debug endpoints
	mux.HandleFunc("GET /api/v1/debug/db/health", dbHealthHandler(pool))
	mux.HandleFunc("POST /api/v1/debug/db/refresh-items", refreshItemsHandler(wc, tf, queries, cfg))
	mux.HandleFunc("POST /api/v1/debug/db/refresh-prices", refreshPricesHandler(uc, queries))
	mux.HandleFunc("GET /api/v1/debug/db/items", listItemsHandler(queries))
	mux.HandleFunc("GET /api/v1/debug/db/jobs", listJobsHandler(queries))

	slog.Info("starting ff14-marketwatch", "port", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		slog.Error("server failed", "err", err)
		os.Exit(1)
	}
}

func runMigrations(sqlDB *sql.DB) error {
	goose.SetBaseFS(db.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(sqlDB, "migrations")
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func dbHealthHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			slog.Error("db health ping failed", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"db": "error", "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"db": "ok"})
	}
}

func refreshItemsHandler(wc *wiki.Client, tf *translation.Fetcher, q *db.Queries, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()

		start := time.Now()

		// create scrape job record
		jobID, err := q.CreateScrapeJob(ctx, "wiki_items")
		if err != nil {
			slog.Error("create scrape job failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db error"})
			return
		}

		finishJob := func(status string, count int, jobErr error) {
			errStr := sql.NullString{}
			if jobErr != nil {
				errStr = sql.NullString{String: jobErr.Error(), Valid: true}
			}
			_ = q.FinishScrapeJob(ctx, db.FinishScrapeJobParams{
				ID:         jobID,
				Status:     status,
				ItemsCount: sql.NullInt32{Int32: int32(count), Valid: true},
				Error:      errStr,
			})
		}

		// fetch wiki items
		items, err := wc.FetchAllItems(ctx)
		if err != nil {
			slog.Error("wiki fetch failed", "err", err)
			finishJob("failed", 0, err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "wiki fetch failed"})
			return
		}

		// upsert items into DB
		upserted := 0
		for _, item := range items {
			if err := q.UpsertItem(ctx, db.UpsertItemParams{
				ID:       int64(item.ItemID),
				NameCn:   item.NameZH,
				Level:    int32(item.Level),
				Job:      item.Job,
				Category: item.Category,
			}); err != nil {
				slog.Error("upsert item failed", "id", item.ItemID, "err", err)
				finishJob("failed", upserted, err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db upsert failed"})
				return
			}
			upserted++
		}

		// fetch and apply translations
		updated, missingTC, missingEN, err := translation.FetchAndSync(ctx, q, tf, cfg.TranslationTCCSVURL, cfg.TranslationENCSVURL)
		if err != nil {
			slog.Error("translation sync failed", "err", err)
			finishJob("failed", upserted, err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "translation sync failed"})
			return
		}

		finishJob("success", upserted, nil)

		writeJSON(w, http.StatusOK, map[string]any{
			"items_upserted":       upserted,
			"translations_updated": updated,
			"missing_tc":           missingTC,
			"missing_en":           missingEN,
			"duration_seconds":     time.Since(start).Seconds(),
		})
	}
}

func refreshPricesHandler(uc *universalis.Client, q *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()

		idsParam := r.URL.Query().Get("ids")
		if idsParam == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ids query param required, e.g. ?ids=5057,5058"})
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
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid item id: " + s})
				return
			}
			itemIDs = append(itemIDs, id)
		}
		if len(itemIDs) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no valid ids"})
			return
		}

		jobID, err := q.CreateScrapeJob(ctx, "universalis_prices")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db error"})
			return
		}

		finishJob := func(status string, count int, jobErr error) {
			errStr := sql.NullString{}
			if jobErr != nil {
				errStr = sql.NullString{String: jobErr.Error(), Valid: true}
			}
			_ = q.FinishScrapeJob(ctx, db.FinishScrapeJobParams{
				ID:         jobID,
				Status:     status,
				ItemsCount: sql.NullInt32{Int32: int32(count), Valid: true},
				Error:      errStr,
			})
		}

		results, err := uc.FetchMulti(ctx, universalis.DataCenterChocobo, itemIDs)
		if err != nil {
			slog.Error("universalis fetch failed", "err", err, "ids", itemIDs)
			finishJob("failed", 0, err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream fetch failed"})
			return
		}

		inserted := 0
		for itemID, resp := range results {
			lastUpload := sql.NullTime{}
			if resp.LastUploadTime > 0 {
				lastUpload = sql.NullTime{
					Time:  time.UnixMilli(resp.LastUploadTime),
					Valid: true,
				}
			}
			if err := q.InsertMarketSnapshot(ctx, db.InsertMarketSnapshotParams{
				ItemID:              int64(itemID),
				WorldOrDc:           universalis.DataCenterChocobo,
				MinPriceNq:          sql.NullInt32{Int32: int32(resp.MinPriceNQ), Valid: true},
				MinPriceHq:          sql.NullInt32{Int32: int32(resp.MinPriceHQ), Valid: true},
				CurrentAvgPrice:     sql.NullString{String: fmt.Sprintf("%.2f", resp.CurrentAveragePrice), Valid: true},
				RegularSaleVelocity: sql.NullString{String: fmt.Sprintf("%.4f", resp.RegularSaleVelocity), Valid: true},
				NqSaleVelocity:      sql.NullString{String: fmt.Sprintf("%.4f", resp.NqSaleVelocity), Valid: true},
				HqSaleVelocity:      sql.NullString{String: fmt.Sprintf("%.4f", resp.HqSaleVelocity), Valid: true},
				UnitsForSale:        sql.NullInt32{Int32: int32(resp.UnitsForSale), Valid: true},
				UnitsSold:           sql.NullInt32{Int32: int32(resp.UnitsSold), Valid: true},
				LastUploadTime:      lastUpload,
			}); err != nil {
				slog.Error("insert market snapshot failed", "itemID", itemID, "err", err)
				finishJob("failed", inserted, err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db insert failed"})
				return
			}
			inserted++
		}

		finishJob("success", inserted, nil)
		writeJSON(w, http.StatusOK, map[string]any{
			"snapshots_inserted": inserted,
			"item_ids":           itemIDs,
		})
	}
}

func listItemsHandler(q *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limitStr := r.URL.Query().Get("limit")
		limit := 20
		if limitStr != "" {
			if n, err := strconv.Atoi(limitStr); err == nil && n > 0 {
				limit = n
			}
		}

		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		items, err := q.ListAllItems(ctx)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if len(items) > limit {
			items = items[:limit]
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
	}
}

func listJobsHandler(q *db.Queries) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		jobs, err := q.ListRecentScrapeJobs(ctx, 20)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// debugWikiHandler is a temporary M2 debug endpoint; superseded by POST /api/v1/admin/scrape/wiki in M3b.
func debugWikiHandler(wc *wiki.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := wc.FetchAllItems(r.Context())
		if err != nil {
			slog.Error("debug wiki fetch failed", "err", err)
			http.Error(w, `{"error":"wiki fetch failed"}`, http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
	}
}

// debugUniversalisHandler is a temporary M1 endpoint; superseded by proper dashboard endpoints in M3b.
func debugUniversalisHandler(uc *universalis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		world := r.URL.Query().Get("world")
		if world == "" {
			world = universalis.DataCenterChocobo
		}

		idsParam := r.URL.Query().Get("ids")
		if idsParam == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ids query param required, e.g. ?ids=5057,5058"})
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
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid item id: " + s})
				return
			}
			itemIDs = append(itemIDs, id)
		}
		if len(itemIDs) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no valid ids"})
			return
		}

		results, err := uc.FetchMulti(r.Context(), world, itemIDs)
		if err != nil {
			slog.Error("debug universalis fetch failed", "err", err, "world", world, "ids", itemIDs)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream fetch failed"})
			return
		}

		writeJSON(w, http.StatusOK, results)
	}
}
