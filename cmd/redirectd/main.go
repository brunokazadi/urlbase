// redirectd is the isolated fast path: redirect resolution, previews, gone
// pages, and click emission (ADR-008). It sets no cookies and serves no
// scripts (FR-012); every response carries X-Robots-Tag: noindex (SC-006).
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"urlbase/internal/analytics"
	"urlbase/internal/platform/cache"
	"urlbase/internal/platform/config"
	"urlbase/internal/platform/geoip"
	"urlbase/internal/platform/obs"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/redisx"
)

func main() {
	logger := obs.NewLogger("redirectd")

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("postgres connect failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// Redis is a cache tier here: losing it degrades latency, not
	// availability — redirectd keeps serving from LRU + PostgreSQL.
	rdb, err := redisx.Connect(ctx, cfg.RedisURL)
	if err != nil {
		logger.Warn("redis unavailable at startup; serving without the Redis tier", "error", err)
		rdb = nil
	}
	if rdb != nil {
		defer func() { _ = rdb.Close() }()
	}

	repo := postgres.NewLinksRepo(pool)
	resolver := cache.New(rdb, func(ctx context.Context, slug string) (*cache.Entry, error) {
		link, err := repo.GetBySlug(ctx, slug)
		if err != nil {
			return nil, err
		}
		if link == nil {
			return nil, nil
		}
		return &cache.Entry{
			LinkID:      link.ID,
			Destination: link.Destination,
			Status:      link.Status,
			ExpiresAt:   link.ExpiresAt,
			CreatedAt:   link.CreatedAt,
		}, nil
	})

	// Click pipeline (ADR-005): buffered worker batching into PostgreSQL.
	// Recording never delays the redirect (FR-038); flush ≤ 10s keeps
	// freshness inside 60s (FR-037). Bounded loss on abnormal crash.
	clicks := postgres.NewClicksRepo(pool)
	worker := analytics.NewWorker(clicks, logger, 10_000, 10*time.Second, 500)
	go worker.Run(ctx)
	defer func() {
		// The worker's Run drains on ctx cancellation; nothing extra needed.
	}()

	geo, err := geoip.Open(cfg.GeoIPDBPath)
	if err != nil {
		logger.Warn("geoip unavailable; country breakdowns will show unknown", "error", err)
	}
	if geo != nil {
		defer func() { _ = geo.Close() }()
	}

	reg := obs.NewRegistry()
	router := newRouter(routerDeps{
		Resolver:   resolver,
		Logger:     logger,
		Metrics:    newMetrics(reg),
		Emitter:    worker,
		Bots:       analytics.NewBotDetector(),
		Geo:        geo,
		PublicHost: cfg.PublicBaseURL.Hostname(),
	})

	router.GET("/healthz", func(c *gin.Context) {
		if err := pool.Ping(c.Request.Context()); err != nil {
			c.String(http.StatusServiceUnavailable, "postgres unreachable")
			return
		}
		c.String(http.StatusOK, "ok")
	})
	router.GET("/metrics", gin.WrapH(obs.Handler(reg)))

	srv := &http.Server{
		Addr:              cfg.RedirectdAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("listening", "addr", cfg.RedirectdAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "error", err)
	}
}
