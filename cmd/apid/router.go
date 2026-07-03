package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"urlbase/internal/identity"
	"urlbase/internal/links"
	"urlbase/internal/platform/cache"
	"urlbase/internal/platform/config"
	"urlbase/internal/platform/postgres"
	"urlbase/internal/platform/redisx"
)

// Consumer-owned capability interfaces (Constitution IV): the handlers name
// exactly what they use; the postgres/redisx types satisfy them.

type linksRepository interface {
	links.SlugInserter
	links.MutationRepo
	ListByOwner(ctx context.Context, ownerID int64, q string, limit int, cursor int64) ([]links.Link, int64, error)
}

type accountsRepository interface {
	identity.AccountStore
	identity.AccountEraser
	FindByID(ctx context.Context, id int64) (*identity.Account, error)
}

type sessionStore interface {
	Create(ctx context.Context, accountID int64) (string, error)
	Get(ctx context.Context, token string) (int64, bool, error)
	Revoke(ctx context.Context, token string) error
	RevokeAll(ctx context.Context, accountID int64) error
}

type rateLimiter interface {
	Allow(ctx context.Context, key string, now time.Time) (bool, time.Duration, error)
}

type cacheInvalidator interface {
	Invalidate(ctx context.Context, slug string) error
}

type nonceStore interface {
	Issue(ctx context.Context, value string) (string, error)
	Consume(ctx context.Context, nonce string) (string, bool, error)
}

// app carries apid's wired dependencies into the handlers.
type app struct {
	cfg           config.Config
	logger        *slog.Logger
	repo          linksRepository
	accounts      accountsRepository
	sessions      sessionStore
	createLimiter rateLimiter
	invalidator   cacheInvalidator
	states        nonceStore
	providers     map[string]*oauthProvider
}

// buildApp wires production dependencies (tests reuse it against
// containers + fake OAuth endpoints).
func buildApp(cfg config.Config, logger *slog.Logger, pool *pgxpool.Pool, rdb *redis.Client) *app {
	linksRepo := postgres.NewLinksRepo(pool)
	return &app{
		cfg:           cfg,
		logger:        logger,
		repo:          linksRepo,
		accounts:      postgres.NewAccountsRepo(pool),
		sessions:      redisx.NewSessionStore(rdb, cfg.SessionTTL),
		createLimiter: redisx.NewSlidingWindow(rdb, "rl:create", cfg.RateCreatePerHour, time.Hour),
		invalidator: cache.New(rdb, func(ctx context.Context, slug string) (*cache.Entry, error) {
			l, err := linksRepo.GetBySlug(ctx, slug)
			if err != nil || l == nil {
				return nil, err
			}
			return &cache.Entry{Destination: l.Destination, Status: l.Status, ExpiresAt: l.ExpiresAt}, nil
		}),
		states:    redisx.NewNonceStore(rdb, "oauth_state", 10*time.Minute),
		providers: newProviders(cfg),
	}
}

// newRouter builds apid's public surface.
func newRouter(a *app) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery(), a.withSession(), a.csrfGuard())

	api := router.Group("/api")
	api.POST("/links", a.handleCreateLink)
	api.GET("/links", a.handleListLinks)
	api.PATCH("/links/:slug", a.handleMutateLink)
	api.DELETE("/links/:slug", a.handleDeleteLink)
	api.GET("/me", a.handleMe)
	api.DELETE("/me", a.handleDeleteAccount)

	auth := router.Group("/auth")
	auth.GET("/:provider/start", a.handleAuthStart)
	auth.GET("/:provider/callback", a.handleAuthCallback)
	auth.POST("/logout", a.handleLogout)

	return router
}
