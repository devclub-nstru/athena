package application

import (
	"log/slog"

	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/config"
	"github.com/devclub-nstru/athena/internal/database"
)

// App is the central container that owns shared dependencies and serves as the
// base point of interaction for routers, handlers, and services.
type App struct {
	Config *config.Config
	Logger *slog.Logger
	DB     *database.DB
	Auth   *auth.Service
}

// New constructs an App with its core dependencies.
func New(cfg *config.Config, logger *slog.Logger, db *database.DB, authSvc *auth.Service) *App {
	return &App{
		Config: cfg,
		Logger: logger,
		DB:     db,
		Auth:   authSvc,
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
