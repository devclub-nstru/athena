package response

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/devclub-nstru/athena/internal/apperror"
)

// ErrorBody is the standard JSON envelope for error responses.
type ErrorBody struct {
	Error *apperror.Error `json:"error"`
}

// JSON writes payload as JSON with the given HTTP status code.
func JSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

// Error writes an apperror.Error as JSON, defaulting unknown errors to 500.
func Error(w http.ResponseWriter, err error) {
	var appErr *apperror.Error
	if !errors.As(err, &appErr) {
		appErr = apperror.Internal("an unexpected error occurred")
	}
	JSON(w, appErr.Status, ErrorBody{Error: appErr})
}
