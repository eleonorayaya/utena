package assignment

import (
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
}

func NewController(service *Service, logger *slog.Logger) *Controller {
	return &Controller{service: service, logger: logger}
}

func (c *Controller) Routes() chi.Router {
	r := chi.NewRouter()
	r.Put("/workspaces/{workspace}/pieces/{id}", c.Assign)
	r.Delete("/workspaces/{workspace}/pieces/{id}", c.Release)
	r.Get("/workspaces/{workspace}/pieces", c.List)
	r.Get("/hosts/{host}/pieces/{id}", c.Holder)
	r.Put("/hosts/{host}/pieces/{id}/project", c.SetProject)
	return r
}

func (c *Controller) fail(w http.ResponseWriter, r *http.Request, err error) {
	apperror.Render(r.Context(), c.logger, w, err)
}

func (c *Controller) project(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req api.PieceProjectRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		c.fail(w, r, apperror.New(apperror.Invalid, "the body must be a JSON object with project"))
		return "", false
	}
	return req.Project, true
}

func (c *Controller) Assign(w http.ResponseWriter, r *http.Request) {
	project, ok := c.project(w, r)
	if !ok {
		return
	}
	if err := c.service.Assign(r.Context(), chi.URLParam(r, "workspace"), chi.URLParam(r, "id"), project); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *Controller) Release(w http.ResponseWriter, r *http.Request) {
	if err := c.service.Release(r.Context(), chi.URLParam(r, "workspace"), chi.URLParam(r, "id")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *Controller) List(w http.ResponseWriter, r *http.Request) {
	pieces, err := c.service.List(r.Context(), chi.URLParam(r, "workspace"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.PieceListResponse{Pieces: pieces})
}

func (c *Controller) Holder(w http.ResponseWriter, r *http.Request) {
	holder, err := c.service.Holder(r.Context(), chi.URLParam(r, "host"), chi.URLParam(r, "id"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.PieceHolderResponse{Piece: holder})
}

func (c *Controller) SetProject(w http.ResponseWriter, r *http.Request) {
	project, ok := c.project(w, r)
	if !ok {
		return
	}
	if err := c.service.SetProject(r.Context(), chi.URLParam(r, "host"), chi.URLParam(r, "id"), project); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
