package oidc

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/server"
)

type Controller struct {
	body  []byte
	paths []string
}

var (
	_ server.Controller = (*Controller)(nil)
	_ server.OpenPather = (*Controller)(nil)
)

func NewController(metadata api.ResourceMetadata, paths []string) (*Controller, error) {
	body, err := json.Marshal(metadata)
	if err != nil {
		return nil, err
	}
	return &Controller{body: append(body, '\n'), paths: paths}, nil
}

func (c *Controller) Routes() chi.Router {
	r := chi.NewRouter()
	for _, p := range c.paths {
		r.Get(p, c.Get)
	}
	return r
}

func (c *Controller) OpenPaths() []string { return c.paths }

func (c *Controller) Get(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(c.body)
}
