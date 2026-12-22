package router

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/devclub-nstru/athena/internal/application"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type healthResponse struct {
	Status      string `json:"status"`
	Environment string `json:"environment"`
	Database    string `json:"database"`
}

// New constructs the root chi router and attaches middleware and routes.
func New(app *application.App) *chi.Mux {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(app.Config.HTTP.RequestTimeout))

	r.Get("/health", healthHandler(app))

	return r
}

func healthHandler(app *application.App) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		resp := healthResponse{
			Status:      "ok",
			Environment: app.Config.Env,
			Database:    "up",
		}
		statusCode := http.StatusOK

		if err := app.DB.Ping(ctx); err != nil {
			app.Logger.Error("health check database ping failed", "error", err)
			resp.Status = "degraded"
			resp.Database = "down"
			statusCode = http.StatusServiceUnavailable
		}

		writeJSON(w, statusCode, resp)
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}
