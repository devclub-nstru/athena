package infraspec

import (
	"net/http"

	"github.com/devclub-nstru/athena/internal/response"
)

// ListResponse is returned by GET /api/infra/specs.
type ListResponse struct {
	Specs []Spec `json:"specs"`
}

// ListHandler serves GET /api/infra/specs.
func ListHandler(w http.ResponseWriter, _ *http.Request) {
	response.JSON(w, http.StatusOK, ListResponse{Specs: Catalog()})
}
