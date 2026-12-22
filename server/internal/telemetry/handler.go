package telemetry

import (
	"net/http"

	"github.com/devclub-nstru/athena/internal/response"
)

// Handler exposes HTTP endpoints for host and Docker telemetry.
type Handler struct {
	collector *Collector
}

// NewHandler constructs a telemetry HTTP Handler.
func NewHandler(collector *Collector) *Handler {
	return &Handler{collector: collector}
}

// Overview serves GET /api/telemetry/overview.
func (h *Handler) Overview(w http.ResponseWriter, _ *http.Request) {
	response.JSON(w, http.StatusOK, h.collector.Snapshot())
}
