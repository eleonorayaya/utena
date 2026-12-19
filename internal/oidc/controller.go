package oidc

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/config"
)

type Controller struct {
	body   []byte
	paths  []string
	logger *slog.Logger
}

func NewController(metadata api.ResourceMetadata, logger *slog.Logger) (*Controller, error) {
	origin, err := config.Origin(metadata.Resource)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(metadata)
	if err != nil {
		return nil, err
	}
	paths := []string{api.WellKnownPath(metadata.Resource)}
	if root := api.WellKnownPath(origin); root != paths[0] {
		paths = append(paths, root)
	}
	return &Controller{body: append(body, '\n'), paths: paths, logger: logger}, nil
}

func (c *Controller) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get(api.WellKnownResource, c.Get)
	r.Get(api.WellKnownResource+"/*", c.Get)
	return r
}

func (c *Controller) OpenPaths() []string { return c.paths }

func (c *Controller) Get(w http.ResponseWriter, r *http.Request) {
	if !slices.Contains(c.paths, r.URL.EscapedPath()) {
		apperror.Render(r.Context(), c.logger, w, apperror.New(apperror.NotFound, "no such route"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(c.body)
}
