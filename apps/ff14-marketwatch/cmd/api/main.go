package main

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"time"

	"io/fs"

	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/config"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/handler"
	appMiddleware "github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/middleware"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/service"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/translation"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/universalis"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/web"
	"github.com/BrianChou-git/projects-monorepo/apps/ff14-marketwatch/internal/wiki"
	"github.com/BrianChou-git/projects-monorepo/packages/httpclient"
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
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

	sqlDB := stdlib.OpenDBFromPool(pool)
	if err := runMigrations(sqlDB); err != nil {
		slog.Error("migration failed", "err", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")

	queries := db.New(sqlDB)

	itemSvc := service.NewItemService(queries)
	dashSvc := service.NewDashboardService(queries)
	itemsH := handler.NewItemsHandler(itemSvc)
	dashH := handler.NewDashboardHandler(dashSvc)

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

	thc := httpclient.New(httpclient.Config{
		UserAgent: cfg.UniversalisUserAgent,
		RateLimit: rate.Limit(5),
		Burst:     2,
	})
	tf := translation.NewFetcher(thc)

	worlds := append([]string{universalis.DataCenterChocobo}, universalis.ChocoboWorlds...)
	scraperSvc := service.NewScraperService(queries, wc, uc, tf, cfg.TranslationTCCSVURL, cfg.TranslationENCSVURL, worlds)
	adminH := handler.NewAdminHandler(scraperSvc)

	webH := web.NewWebHandler(itemSvc, dashSvc, itemSvc, scraperSvc)

	r := chi.NewRouter()

	r.Use(chiMiddleware.RequestID)
	r.Use(chiMiddleware.Logger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:3000", "http://localhost:5173"},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Static assets (embedded)
	staticFS, err := fs.Sub(web.StaticFS, "static")
	if err != nil {
		slog.Error("failed to create static sub-fs", "err", err)
		os.Exit(1)
	}
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	// HTML pages
	r.Get("/", webH.DashboardHTML)
	r.Get("/items", webH.ItemsHTML)
	r.Get("/items/table", webH.ItemsTableHTML)
	r.Get("/items/{id}", webH.ItemDetailHTML)
	r.Get("/items/{id}/market", webH.ItemMarketHTML)
	r.Get("/admin", webH.AdminHTML)
	r.Get("/admin/jobs-table", webH.AdminJobsTableHTML)

	r.Get("/health", healthHandler)

	// Let the CORS middleware handle any OPTIONS (method-not-allowed fallback).
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	})

	r.Route("/api/v1", func(r chi.Router) {
		// M3b query endpoints
		r.Route("/items", func(r chi.Router) {
			r.Get("/", itemsH.List)
			r.Get("/{id}", itemsH.Get)
			r.Get("/{id}/history", itemsH.History)
		})
		r.Get("/dashboard", dashH.Get)

		// M3c admin endpoints (bearer auth required)
		r.Route("/admin", func(r chi.Router) {
			r.Use(chiMiddleware.Timeout(5 * time.Minute))
			r.Use(appMiddleware.RequireBearerToken(cfg.AdminToken))
			r.Post("/scrape/wiki", adminH.ScrapeWiki)
			r.Post("/scrape/prices", adminH.ScrapePrices)
			r.Post("/sync/translations", adminH.SyncTranslations)
			r.Get("/jobs", adminH.ListJobs)
		})
	})

	slog.Info("starting ff14-marketwatch", "port", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, r); err != nil {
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
