package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/devclub-nstru/athena/internal/auth"
	"github.com/devclub-nstru/athena/internal/bootstrap"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, srv, err := bootstrap.New(ctx)
	if err != nil {
		return err
	}
	defer app.Close()

	if app.DB != nil {
		app.DB.StartMonitor(ctx)
	}
	if app.Runtime != nil {
		app.Runtime.StartMonitor(ctx)
	}
	if app.Telemetry != nil {
		app.Telemetry.Start(ctx)
	}
	if app.Scheduler != nil {
		app.Scheduler.Start(ctx)
	}
	if app.Auth != nil {
		app.Auth.StartSessionCleanup(ctx, auth.DefaultSessionCleanupInterval, auth.DefaultSessionRetention)
	}
	if app.UnauthLimiter != nil {
		app.UnauthLimiter.StartCleanup(ctx, app.Config.RateLimit.CleanupInterval)
	}
	if app.AuthLimiter != nil {
		app.AuthLimiter.StartCleanup(ctx, app.Config.RateLimit.CleanupInterval)
	}

	errCh := make(chan error, 1)
	go func() {
		app.Logger.Info("starting HTTP server",
			"addr", srv.Addr,
			"env", app.Config.Env,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return err
		}
		return nil
	case <-ctx.Done():
		stop()
		app.Logger.Info("shutdown signal received, draining connections")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), app.Config.HTTP.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}

	app.Logger.Info("server stopped cleanly")
	return nil
}
