package apperrors

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// AppError is the common shape for all domain-level errors.
type AppError struct {
	Code    int    // HTTP status
	Kind    string // machine-readable kind
	Message string
	Err     error // wrapped cause, if any
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error { return e.Err }

func NewValidationError(msg string) *AppError {
	return &AppError{Code: http.StatusBadRequest, Kind: "validation_error", Message: msg}
}

func NewNotFoundError(msg string) *AppError {
	return &AppError{Code: http.StatusNotFound, Kind: "not_found", Message: msg}
}

func NewConflictError(msg string) *AppError {
	return &AppError{Code: http.StatusConflict, Kind: "conflict", Message: msg}
}

func NewForbiddenError(msg string) *AppError {
	return &AppError{Code: http.StatusForbidden, Kind: "forbidden", Message: msg}
}

func NewDatabaseError(msg string, err error) *AppError {
	return &AppError{Code: http.StatusInternalServerError, Kind: "database_error", Message: msg, Err: err}
}

func NewInternalError(msg string, err error) *AppError {
	return &AppError{Code: http.StatusInternalServerError, Kind: "internal_error", Message: msg, Err: err}
}

// HandleError writes an AppError (or a generic 500) to the gin context.
func HandleError(c *gin.Context, err error) {
	if appErr, ok := err.(*AppError); ok {
		c.JSON(appErr.Code, gin.H{"error": gin.H{"kind": appErr.Kind, "message": appErr.Message}})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"kind": "internal_error", "message": err.Error()}})
}
