package server

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/apperror"
)

const healthPath = "/healthz"

type Authenticator interface {
	Authenticate(ctx context.Context, authorization string) (subject, reason string)
}

type TokenAuth struct {
	want [sha256.Size]byte
}

var _ Authenticator = (*TokenAuth)(nil)

func NewTokenAuth(token string) *TokenAuth {
	return &TokenAuth{want: sha256.Sum256([]byte(token))}
}

func (a *TokenAuth) Authenticate(_ context.Context, authorization string) (string, string) {
	if presented, ok := bearer(authorization); ok {
		got := sha256.Sum256([]byte(presented))
		if subtle.ConstantTimeCompare(got[:], a.want[:]) == 1 {
			return "", ""
		}
	}
	if authorization == "" {
		return "", "missing"
	}
	return "", "wrong"
}

type subjectKey struct{}

func Subject(ctx context.Context) string {
	s, _ := ctx.Value(subjectKey{}).(string)
	return s
}

func NewHandler(logger *slog.Logger, token string, controllers ...Controller) http.Handler {
	return NewAuthHandler(logger, NewTokenAuth(token), controllers...)
}

type OpenPather interface {
	OpenPaths() []string
}

func NewAuthHandler(logger *slog.Logger, auth Authenticator, controllers ...Controller) http.Handler {
	var open []string
	for _, c := range controllers {
		if o, ok := c.(OpenPather); ok {
			open = append(open, o.OpenPaths()...)
		}
	}
	return RequireAuth(logger, auth, NewRouter(logger, controllers...), open)
}

func RequireAuth(logger *slog.Logger, auth Authenticator, next http.Handler, open []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && (r.URL.EscapedPath() == healthPath || slices.Contains(open, r.URL.EscapedPath())) {
			next.ServeHTTP(w, r)
			return
		}
		subject, reason := auth.Authenticate(r.Context(), r.Header.Get("Authorization"))
		if reason == "" {
			if subject != "" {
				r = r.WithContext(context.WithValue(r.Context(), subjectKey{}, subject))
			}
			next.ServeHTTP(w, r)
			return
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
