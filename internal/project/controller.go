package project

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/render"
)

const maxBody = 1 << 20

type Controller struct {
	service *Service
	logger  *slog.Logger
	actor   func(ctx context.Context, header string) (string, error)
}

func (c *Controller) WithActor(actor func(ctx context.Context, header string) (string, error)) *Controller {
	c.actor = actor
	return c
}

func NewController(service *Service, logger *slog.Logger) *Controller {
	return &Controller{service: service, logger: logger}
}

func (c *Controller) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/hosts/{host}/projects", c.CreateProject)
	r.Get("/hosts/{host}/projects", c.ListProjects)
	r.Delete("/hosts/{host}/projects/{name}", c.DeleteProject)
	return r
}

func (c *Controller) CreateProject(w http.ResponseWriter, r *http.Request) {
	var req api.CreateProjectRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apperror.Render(r.Context(), c.logger, w, apperror.New(apperror.Invalid, "the body must be a JSON object with name and repos"))
		return
	}
	var creator string
	if c.actor != nil {
		var err error
		if creator, err = c.actor(r.Context(), r.Header.Get(api.CallerHeader)); err != nil {
			apperror.Render(r.Context(), c.logger, w, err)
			return
		}
	}
	p, err := c.service.Create(r.Context(), creator, chi.URLParam(r, "host"), req.Name, req.Repos)
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.ProjectResponse{Project: p})
}

func (c *Controller) ListProjects(w http.ResponseWriter, r *http.Request) {
	list, err := c.service.List(r.Context(), chi.URLParam(r, "host"), r.URL.Query().Get("counts") == "true")
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusOK, list)
}

func (c *Controller) DeleteProject(w http.ResponseWriter, r *http.Request) {
	if err := c.service.Remove(r.Context(), chi.URLParam(r, "host"), chi.URLParam(r, "name")); err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
