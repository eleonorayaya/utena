package server

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
)

const healthPath = "/healthz"

type Authenticator interface {
	Authenticate(ctx context.Context, authorization string) (subject, username, reason string)
}

type TokenAuth struct {
	want [sha256.Size]byte
}

var _ Authenticator = (*TokenAuth)(nil)

func NewTokenAuth(token string) *TokenAuth {
	return &TokenAuth{want: sha256.Sum256([]byte(token))}
}

func (a *TokenAuth) Authenticate(_ context.Context, authorization string) (subject, username, reason string) {
	if presented, ok := bearer(authorization); ok {
		got := sha256.Sum256([]byte(presented))
		if subtle.ConstantTimeCompare(got[:], a.want[:]) == 1 {
			return "", "", ""
		}
	}
	if authorization == "" {
		return "", "", "missing"
	}
	return "", "", "wrong"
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
		if p := r.URL.EscapedPath(); r.Method == http.MethodGet && (p == healthPath || slices.Contains(open, p)) {
			next.ServeHTTP(w, r)
			return
		}
		subject, username, reason := auth.Authenticate(r.Context(), r.Header.Get("Authorization"))
		if reason == "" {
			ctx := r.Context()
			if subject != "" {
				ctx = api.WithSubject(ctx, subject)
			}
			if username != "" {
				ctx = api.WithUsername(ctx, username)
			}
			ctx = api.WithRequestPath(ctx, r.URL.Path)
			if token := r.Header.Get(api.TokenHeader); token != "" {
				ctx = api.WithAgentToken(ctx, token)
			}
			if subject == "" {
				if name := r.Header.Get(api.UserHeader); api.PersonPattern().MatchString(name) {
					ctx = api.WithUsername(ctx, name)
				}
			}
			r = r.WithContext(ctx)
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
