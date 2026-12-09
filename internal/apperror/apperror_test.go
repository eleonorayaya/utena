package apperror_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
)

func TestRender_MapsEachCategoryToItsStatusAndBody(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		err          error
		wantStatus   int
		wantCategory apperror.Category
		wantMessage  string
	}{
		{"not found", apperror.New(apperror.NotFound, "no such host"), 404, "not_found", "no such host"},
		{"invalid", apperror.New(apperror.Invalid, "bad name"), 400, "invalid", "bad name"},
		{"conflict", apperror.New(apperror.Conflict, "name taken"), 409, "conflict", "name taken"},
		{"unauthorized", apperror.New(apperror.Unauthorized, "missing or invalid token"), 401, "unauthorized", "missing or invalid token"},
		{"forbidden", apperror.New(apperror.Forbidden, "ws.a may not approve work T1: needs work:T1:approve"), 403, "forbidden", "ws.a may not approve work T1: needs work:T1:approve"},
		{"unavailable", apperror.Wrap(apperror.Unavailable, "database unavailable", errors.New("boom")), 503, "unavailable", "database unavailable"},
		{"wrapped app error", fmt.Errorf("lookup: %w", apperror.New(apperror.NotFound, "no such repo")), 404, "not_found", "no such repo"},
		{"other error", errors.New("secret detail"), 500, "internal", "internal error"},
		{"internal app error", apperror.New(apperror.Internal, "secret detail"), 500, "internal", "internal error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var logs strings.Builder
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			rec := httptest.NewRecorder()

			apperror.Render(context.Background(), logger, rec, tt.err)

			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			var body apperror.Body
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.Equal(t, tt.wantCategory, body.Error.Category)
			assert.Equal(t, tt.wantMessage, body.Error.Message)
			assert.NotContains(t, rec.Body.String(), "secret detail")
			if tt.wantStatus == http.StatusInternalServerError {
				assert.Contains(t, logs.String(), "secret detail")
			}
		})
	}
}

func TestRender_BodyShape(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	apperror.Render(context.Background(), slog.New(slog.NewTextHandler(io.Discard, nil)), rec, apperror.New(apperror.Unavailable, "down"))

	assert.JSONEq(t, `{"error":{"category":"unavailable","message":"down"}}`, rec.Body.String())
}
