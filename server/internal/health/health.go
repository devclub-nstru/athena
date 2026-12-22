package health

import (
	"context"
	"net/http"
	"time"

	"github.com/devclub-nstru/athena/internal/application"
	"github.com/devclub-nstru/athena/internal/config"
	"github.com/devclub-nstru/athena/internal/response"
)

// Response represents the JSON payload returned by GET /health.
type Response struct {
	Status      string     `json:"status"`
	Environment string     `json:"environment"`
	Database    string     `json:"database"`
	Docker      string     `json:"docker"`
	Auth        AuthStatus `json:"auth"`
}

// AuthStatus describes the active authentication mode and enabled providers.
type AuthStatus struct {
	Mode      config.AuthMode `json:"mode"`
	BackupKey bool            `json:"backup_key"`
	Kael      bool            `json:"kael"`
}

// Handler returns an http.HandlerFunc that reports database, docker, and auth status.
func Handler(app *application.App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		authMode := app.Config.AuthMode()
		resp := Response{
			Status:      "ok",
			Environment: app.Config.Env,
			Database:    "up",
			Docker:      "down",
			Auth: AuthStatus{
				Mode:      authMode,
				BackupKey: app.Config.AllowsBackupKeyAuth(),
				Kael:      app.Config.AllowsKaelAuth(),
			},
		}
		statusCode := http.StatusOK

		if app.DB == nil {
			resp.Status = "degraded"
			resp.Database = "down"
			statusCode = http.StatusServiceUnavailable
		} else if err := app.DB.Ping(ctx); err != nil {
			app.Logger.Error("health check database ping failed", "error", err)
			resp.Status = "degraded"
			resp.Database = "down"
			statusCode = http.StatusServiceUnavailable
		}

		if app.Runtime != nil {
			if err := app.Runtime.Ping(ctx); err == nil {
				resp.Docker = "up"
			} else {
				resp.Status = "degraded"
			}
		} else {
			resp.Status = "degraded"
		}

		if authMode == config.AuthModeDisabled {
			resp.Status = "degraded"
		}

		response.JSON(w, statusCode, resp)
	}
}
