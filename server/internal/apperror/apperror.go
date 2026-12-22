package apperror

import (
	"fmt"
	"net/http"
)

// Error represents a structured application error suitable for HTTP responses.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"-"`
	Details any    `json:"details,omitempty"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// New constructs a structured Error with the given HTTP status, code, and message.
func New(status int, code, message string) *Error {
	return &Error{
		Status:  status,
		Code:    code,
		Message: message,
	}
}

// WithDetails attaches optional structured details to an Error copy.
func (e *Error) WithDetails(details any) *Error {
	clone := *e
	clone.Details = details
	return &clone
}

// BadRequest returns a 400 error.
func BadRequest(code, message string) *Error {
	return New(http.StatusBadRequest, code, message)
}

// Unauthorized returns a 401 error.
func Unauthorized(code, message string) *Error {
	return New(http.StatusUnauthorized, code, message)
}

// Forbidden returns a 403 error.
func Forbidden(code, message string) *Error {
	return New(http.StatusForbidden, code, message)
}

// NotFound returns a 404 error.
func NotFound(code, message string) *Error {
	return New(http.StatusNotFound, code, message)
}

// Conflict returns a 409 error.
func Conflict(code, message string) *Error {
	return New(http.StatusConflict, code, message)
}

// TooManyRequests returns a 429 error.
func TooManyRequests(code, message string) *Error {
	return New(http.StatusTooManyRequests, code, message)
}

// ServiceUnavailable returns a 503 error.
func ServiceUnavailable(code, message string) *Error {
	return New(http.StatusServiceUnavailable, code, message)
}

// Internal returns a 500 error.
func Internal(message string) *Error {
	return New(http.StatusInternalServerError, "internal_error", message)
}

// AuthDisabled returns the standard 503 error when AUTH_PRIVATE_KEY_PATH is unset.
func AuthDisabled(mode string) *Error {
	return ServiceUnavailable(
		"auth_disabled",
		"authentication is disabled because AUTH_PRIVATE_KEY_PATH is not configured",
	).WithDetails(map[string]string{"mode": mode})
}
