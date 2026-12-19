package repo

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/render"
)

type Controller struct {
	service *Service
	logger  *slog.Logger
}

func NewController(service *Service, logger *slog.Logger) *Controller {
	return &Controller{service: service, logger: logger}
}

func (c *Controller) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/repos", c.AddRepo)
	r.Get("/repos", c.ListRepos)
	r.Delete("/repos/{name}", c.RemoveRepo)
	r.Put("/workspaces/{workspace}/checkouts/{repo}", c.RecordCheckout)
	r.Delete("/workspaces/{workspace}/checkouts", c.ClearCheckouts)
	return r
}

func (c *Controller) AddRepo(w http.ResponseWriter, r *http.Request) {
	var req api.AddRepoRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apperror.Render(r.Context(), c.logger, w, apperror.New(apperror.Invalid, "the body must be a JSON object with name and url"))
		return
	}
	repo, err := c.service.Add(r.Context(), req.Name, req.URL)
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.RepoResponse{Repo: repo})
}

func (c *Controller) ListRepos(w http.ResponseWriter, r *http.Request) {
	repos, err := c.service.List(r.Context())
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusOK, api.ListReposResponse{Repos: repos})
}

func (c *Controller) RemoveRepo(w http.ResponseWriter, r *http.Request) {
	if err := c.service.Remove(r.Context(), chi.URLParam(r, "name")); err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *Controller) RecordCheckout(w http.ResponseWriter, r *http.Request) {
	repo, err := c.service.RecordCheckout(r.Context(), chi.URLParam(r, "workspace"), chi.URLParam(r, "repo"))
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusOK, api.RepoResponse{Repo: repo})
}

func (c *Controller) ClearCheckouts(w http.ResponseWriter, r *http.Request) {
	if err := c.service.ClearCheckouts(r.Context(), chi.URLParam(r, "workspace")); err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
