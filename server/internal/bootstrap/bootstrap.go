package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/devclub-nstru/athena/internal/application"
	"github.com/devclub-nstru/athena/internal/audit"
	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/config"
	"github.com/devclub-nstru/athena/internal/crypto"
	"github.com/devclub-nstru/athena/internal/database"
	"github.com/devclub-nstru/athena/internal/dockerhub"
	"github.com/devclub-nstru/athena/internal/infraops"
	"github.com/devclub-nstru/athena/internal/ratelimit"
	"github.com/devclub-nstru/athena/internal/router"
	"github.com/devclub-nstru/athena/internal/runtime"
	"github.com/devclub-nstru/athena/internal/scheduler"
	"github.com/devclub-nstru/athena/internal/telemetry"
	"github.com/devclub-nstru/athena/internal/workload"
)

// New loads configuration, initializes shared infrastructure, builds the
// application container, and prepares the HTTP server.
func New(ctx context.Context) (*application.App, *http.Server, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, fmt.Errorf("load config: %w", err)
	}

	logger := newLogger(cfg.Env)

	db, err := database.New(ctx, cfg.Database, logger)
	if err != nil {
		return nil, nil, fmt.Errorf("init database: %w", err)
	}

	auditRepo := audit.NewPostgresRepository(db.Pool)
	auditSvc := audit.NewService(auditRepo, logger)

	var authSvc *auth.Service
	if cfg.Auth.HasPrivateKey() {
		signer, err := auth.LoadKeySigner(cfg.Auth.PrivateKeyPath, cfg.Auth.PreviousPublicKeyPaths...)
		if err != nil {
			db.Close()
			return nil, nil, fmt.Errorf("load auth private key: %w", err)
		}
		repo := auth.NewPostgresRepository(db.Pool)
		authSvc = auth.NewService(cfg, repo, signer, logger)
		authSvc.SetAuditor(auditSvc)
		logger.Info("auth signing keys loaded",
			"active_kid", signer.ActiveKeyID(),
			"trusted_keys", signer.TrustedKeyCount(),
		)
	}

	logger.Info("auth mode initialized",
		"mode", cfg.AuthMode(),
		"backup_key", cfg.AllowsBackupKeyAuth(),
		"kael", cfg.AllowsKaelAuth(),
	)

	if cfg.Secrets.KeyPath == "" {
		db.Close()
		return nil, nil, fmt.Errorf("ATHENA_SECRETS_KEY_PATH is required for workload secret encryption")
	}
	cipher, err := crypto.LoadCipher(cfg.Secrets.KeyPath)
	if err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("load secrets key: %w", err)
	}

	dockerClient, err := runtime.NewDockerClient(ctx, cfg.Docker.Host, logger)
	if err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("init docker runtime: %w", err)
	}

	telemetryCollector := telemetry.NewCollector(dockerClient, telemetry.DefaultSampleInterval, logger)
	hubClient := dockerhub.NewClient()

	workloadRepo := workload.NewPostgresRepository(db.Pool)
	workloadSvc := workload.NewService(workloadRepo, cipher, auditSvc, logger)
	workloadSvc.SetRuntime(dockerClient)
	infraOps := infraops.NewBundle(workloadSvc, dockerClient, auditSvc, logger)
	ctrl := scheduler.NewController(workloadRepo, workloadSvc, dockerClient, cfg.Docker.Network, cfg.Docker.ReconcileInterval, logger)
	workloadSvc.SetCoordinator(ctrl)

	unauthLimiter := ratelimit.New(ratelimit.Config{
		Rate:       cfg.RateLimit.UnauthRPS,
		Burst:      cfg.RateLimit.UnauthBurst,
		MaxBuckets: cfg.RateLimit.UnauthMaxBuckets,
		IdleTTL:    cfg.RateLimit.IdleTTL,
	})
	authLimiter := ratelimit.New(ratelimit.Config{
		Rate:       cfg.RateLimit.AuthRPS,
		Burst:      cfg.RateLimit.AuthBurst,
		MaxBuckets: cfg.RateLimit.AuthMaxBuckets,
		IdleTTL:    cfg.RateLimit.IdleTTL,
	})

	app := application.New(cfg, logger, db, authSvc, auditSvc, dockerClient, telemetryCollector, hubClient, workloadSvc, infraOps, ctrl, unauthLimiter, authLimiter)
	handler := router.New(app)

	srv := &http.Server{
		Addr:         cfg.HTTP.Addr(),
		Handler:      handler,
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
		IdleTimeout:  cfg.HTTP.IdleTimeout,
	}

	return app, srv, nil
}

func newLogger(env string) *slog.Logger {
	var handler slog.Handler
	if env == "production" {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})
	} else {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})
	}
	return slog.New(handler)
}
