// apid is the write path and query API: OAuth, sessions, link management,
// safety, reports, and analytics queries (ADR-008).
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

	"urlbase/internal/platform/config"
	"urlbase/internal/platform/obs"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/redisx"
)

func main() {
	logger := obs.NewLogger("apid")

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

	// Sessions and rate limiting live in Redis: apid cannot run without it.
	rdb, err := redisx.Connect(ctx, cfg.RedisURL)
	if err != nil {
		logger.Error("redis connect failed", "error", err)
		os.Exit(1)
	}
	defer func() { _ = rdb.Close() }()

	reg := obs.NewRegistry()

	router := newRouter(&app{
		cfg:           cfg,
		logger:        logger,
		repo:          postgres.NewLinksRepo(pool),
		createLimiter: redisx.NewSlidingWindow(rdb, "rl:create", cfg.RateCreatePerHour, time.Hour),
	})

	router.GET("/healthz", func(c *gin.Context) {
		if err := pool.Ping(c.Request.Context()); err != nil {
			c.String(http.StatusServiceUnavailable, "postgres unreachable")
			return
		}
		if err := rdb.Ping(c.Request.Context()).Err(); err != nil {
			c.String(http.StatusServiceUnavailable, "redis unreachable")
			return
		}
		c.String(http.StatusOK, "ok")
	})
	router.GET("/metrics", gin.WrapH(obs.Handler(reg)))

	srv := &http.Server{
		Addr:              cfg.APIDAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("listening", "addr", cfg.APIDAddr)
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
