package application

import (
	"log/slog"

	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/config"
	"github.com/devclub-nstru/athena/internal/database"
	"github.com/devclub-nstru/athena/internal/dockerhub"
	"github.com/devclub-nstru/athena/internal/infraops"
	"github.com/devclub-nstru/athena/internal/ratelimit"
	"github.com/devclub-nstru/athena/internal/runtime"
	"github.com/devclub-nstru/athena/internal/scheduler"
	"github.com/devclub-nstru/athena/internal/telemetry"
	"github.com/devclub-nstru/athena/internal/workload"
)

// App is the central container that owns shared dependencies and serves as the
// base point of interaction for routers, handlers, and services.
type App struct {
	Config        *config.Config
	Logger        *slog.Logger
	DB            *database.DB
	Auth          *auth.Service
	Audit         *audit.Service
	Runtime       runtime.Runtime
	Telemetry     *telemetry.Collector
	DockerHub     *dockerhub.Client
	Workloads     *workload.Service
	InfraOps      *infraops.Bundle
	Scheduler     *scheduler.Controller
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
	rt runtime.Runtime,
	tel *telemetry.Collector,
	hub *dockerhub.Client,
	workloadSvc *workload.Service,
	infraOps *infraops.Bundle,
	ctrl *scheduler.Controller,
	unauthLimiter *ratelimit.Limiter,
	authLimiter *ratelimit.Limiter,
) *App {
	return &App{
		Config:        cfg,
		Logger:        logger,
		DB:            db,
		Auth:          authSvc,
		Audit:         auditSvc,
		Runtime:       rt,
		Telemetry:     tel,
		DockerHub:     hub,
		Workloads:     workloadSvc,
		InfraOps:      infraOps,
		Scheduler:     ctrl,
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
