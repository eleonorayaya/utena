package server

import (
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/eleonorayaya/utena/internal/apperror"
)

const healthPath = "/healthz"

func NewHandler(logger *slog.Logger, token string, controllers ...Controller) http.Handler {
	return RequireToken(logger, token, NewRouter(logger, controllers...))
}

func RequireToken(logger *slog.Logger, token string, next http.Handler) http.Handler {
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.EscapedPath() == healthPath {
			next.ServeHTTP(w, r)
			return
		}
		header := r.Header.Get("Authorization")
		presented, ok := bearer(header)
		if ok {
			got := sha256.Sum256([]byte(presented))
			if subtle.ConstantTimeCompare(got[:], want[:]) == 1 {
				next.ServeHTTP(w, r)
				return
			}
		}
		reason := "wrong"
		if header == "" {
			reason = "missing"
		}
		logger.WarnContext(r.Context(), "request rejected",
			"method", r.Method, "path", r.URL.Path, "remote", r.RemoteAddr, "token", reason)
		w.Header().Set("WWW-Authenticate", "Bearer")
		apperror.Render(r.Context(), logger, w, apperror.New(apperror.Unauthorized, "missing or invalid token"))
	})
}

func bearer(header string) (string, bool) {
	scheme, value, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || value == "" {
		return "", false
	}
	return value, true
}
