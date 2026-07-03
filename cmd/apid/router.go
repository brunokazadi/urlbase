package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"urlbase/internal/links"
	"urlbase/internal/platform/config"
)

// rateLimiter is the limiting capability the handlers consume;
// redisx.SlidingWindow satisfies it.
type rateLimiter interface {
	Allow(ctx context.Context, key string, now time.Time) (bool, time.Duration, error)
}

// app carries apid's wired dependencies into the handlers.
type app struct {
	cfg           config.Config
	logger        *slog.Logger
	repo          links.SlugInserter
	createLimiter rateLimiter
}

// newRouter builds apid's public surface. Session, CSRF, auth, safety, and
// analytics routes attach here as their stories land (US2–US4).
func newRouter(a *app) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())

	api := router.Group("/api")
	api.POST("/links", a.handleCreateLink)

	return router
}
