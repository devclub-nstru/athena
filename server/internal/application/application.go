package application

import (
	"log/slog"

	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/config"
	"github.com/devclub-nstru/athena/internal/database"
	"github.com/devclub-nstru/athena/internal/ratelimit"
)

// App is the central container that owns shared dependencies and serves as the
// base point of interaction for routers, handlers, and services.
type App struct {
	Config        *config.Config
	Logger        *slog.Logger
	DB            *database.DB
	Auth          *auth.Service
	Audit         *audit.Service
	UnauthLimiter *ratelimit.Limiter
	AuthLimiter   *ratelimit.Limiter
}

// New constructs an App with its core dependencies.
func New(
	cfg *config.Config,
	logger *slog.Logger,
	db *database.DB,
	authSvc *auth.Service,
	auditSvc *audit.Service,
	unauthLimiter *ratelimit.Limiter,
	authLimiter *ratelimit.Limiter,
) *App {
	return &App{
		Config:        cfg,
		Logger:        logger,
		DB:            db,
		Auth:          authSvc,
		Audit:         auditSvc,
		UnauthLimiter: unauthLimiter,
		AuthLimiter:   authLimiter,
	}
}

// Close releases resources owned by the application.
func (a *App) Close() {
	if a == nil {
		return
	}
	if a.DB != nil {
		a.DB.Close()
	}
}
