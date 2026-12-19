package apperror

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

type Category string

const (
	NotFound     Category = "not_found"
	Invalid      Category = "invalid"
	Conflict     Category = "conflict"
	Unavailable  Category = "unavailable"
	Unauthorized Category = "unauthorized"
	Forbidden    Category = "forbidden"
	Internal     Category = "internal"
)

type Error struct {
	Category Category
	Message  string
	Err      error
}

func New(category Category, message string) *Error {
	return &Error{Category: category, Message: message}
}

func Wrap(category Category, message string, err error) *Error {
	return &Error{Category: category, Message: message, Err: err}
}

func (e *Error) Error() string {
	if e.Err == nil {
		return e.Message
	}
	return e.Message + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

func Status(category Category) int {
	switch category {
	case NotFound:
		return http.StatusNotFound
	case Invalid:
		return http.StatusBadRequest
	case Conflict:
		return http.StatusConflict
	case Unauthorized:
		return http.StatusUnauthorized
	case Forbidden:
		return http.StatusForbidden
	case Unavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

type Body struct {
	Error Detail `json:"error"`
}

type Detail struct {
	Category Category `json:"category"`
	Message  string   `json:"message"`
}

const internalMessage = "internal error"

func Render(ctx context.Context, logger *slog.Logger, w http.ResponseWriter, err error) {
	var appErr *Error
	if !errors.As(err, &appErr) {
		appErr = &Error{Category: Internal, Message: internalMessage, Err: err}
	}
	category, message := appErr.Category, appErr.Message
	switch category {
	case NotFound, Invalid, Conflict, Unauthorized, Forbidden:
	case Unavailable:
		logger.WarnContext(ctx, "request failed", "category", string(category), "error", err)
	default:
		category, message = Internal, internalMessage
		attrs := []any{"category", string(category), "error", err}
		var detail slog.LogValuer
		if errors.As(err, &detail) {
			attrs = append(attrs, "detail", detail)
		}
		logger.ErrorContext(ctx, "request failed", attrs...)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(Status(category))
	_ = json.NewEncoder(w).Encode(Body{Error: Detail{Category: category, Message: message}})
}
