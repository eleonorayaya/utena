package server

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
)

type Controller interface {
	Routes() chi.Router
}

func NewRouter(logger *slog.Logger, controllers ...Controller) http.Handler {
	r := chi.NewRouter()
	r.Use(requestLog(logger), recoverPanics(logger))
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		apperror.Render(req.Context(), logger, w, apperror.New(apperror.NotFound, "no such route"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		apperror.Render(req.Context(), logger, w, apperror.New(apperror.Invalid, "method not allowed"))
	})
	for _, c := range controllers {
		err := chi.Walk(c.Routes(), func(method, route string, h http.Handler, _ ...func(http.Handler) http.Handler) error {
			r.Method(method, route, h)
			return nil
		})
		if err != nil {
			panic(err)
		}
	}
	return r
}

func requestLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			defer func() {
				attrs := []any{"method", r.Method, "path", r.URL.Path, "status", ww.Status(), "duration", time.Since(start)}
				if sub := api.Subject(r.Context()); sub != "" {
					attrs = append(attrs, "sub", sub)
				}
				logger.InfoContext(r.Context(), "request", attrs...)
			}()
			next.ServeHTTP(ww, r)
		})
	}
}

func recoverPanics(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if v == http.ErrAbortHandler {
					panic(v)
				}
				logger.ErrorContext(r.Context(), "panic", "panic", v, "stack", string(debug.Stack()))
				apperror.Render(r.Context(), logger, w, apperror.New(apperror.Internal, "panic"))
			}()
			next.ServeHTTP(w, r)
		})
	}
}
