package main

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/cmd/api/assets"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/config"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/db"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/handler"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/middleware"
	"github.com/BrianChou-git/projects-monorepo/apps/urlshortener/internal/service"
	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"golang.org/x/time/rate"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(context.Background()); err != nil {
		slog.Error("failed to ping database", "error", err)
		os.Exit(1)
	}
	slog.Info("database connected")

	queries := db.New(stdlib.OpenDBFromPool(pool))
	svc := service.NewURLService(queries, cfg.BaseURL)
	h := handler.NewHandler(svc)

	shortenLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/10), 5)
	redirectLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/60), 10)
	statsLimiter := middleware.NewRateLimiter(rate.Every(time.Minute/30), 5)

	frontendSubFS, err := fs.Sub(assets.FS, "frontend")
	if err != nil {
		slog.Error("failed to load frontend", "error", err)
		os.Exit(1)
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: cfg.AllowedOrigins,
		AllowedMethods: []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders: []string{"Content-Type"},
		MaxAge:         300,
	}))

	r.Get("/health", handler.Health)
	r.Get("/top", h.Top)
	r.With(shortenLimiter.Middleware).Post("/shorten", h.Shorten)
	r.With(redirectLimiter.Middleware).Get("/{code}", h.Redirect)
	r.With(statsLimiter.Middleware).Get("/stats/{code}", h.Stats)
	r.Handle("/*", http.FileServer(http.FS(frontendSubFS)))

	addr := fmt.Sprintf(":%s", cfg.Port)
	slog.Info("server starting", "addr", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
