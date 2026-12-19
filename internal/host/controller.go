package host

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/render"
)

const maxBody = 1 << 16

type Controller struct {
	service *Service
	logger  *slog.Logger
}

func NewController(service *Service, logger *slog.Logger) *Controller {
	return &Controller{service: service, logger: logger}
}

func (c *Controller) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/hosts", c.Create)
	r.Get("/hosts", c.List)
	r.Get("/hosts/{name}", c.Get)
	r.Delete("/hosts/{name}", c.Delete)
	return r
}

func (c *Controller) Create(w http.ResponseWriter, r *http.Request) {
	var req api.CreateHostRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apperror.Render(r.Context(), c.logger, w, apperror.New(apperror.Invalid, "request body must be a JSON object with name and endpoint"))
		return
	}
	h, err := c.service.Create(r.Context(), req.Name, req.Endpoint)
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.HostResponse{Host: h})
}

func (c *Controller) List(w http.ResponseWriter, r *http.Request) {
	hosts, err := c.service.List(r.Context())
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusOK, api.HostListResponse{Hosts: hosts})
}

func (c *Controller) Get(w http.ResponseWriter, r *http.Request) {
	h, err := c.service.Get(r.Context(), chi.URLParam(r, "name"))
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusOK, api.HostResponse{Host: h})
}

func (c *Controller) Delete(w http.ResponseWriter, r *http.Request) {
	if err := c.service.Delete(r.Context(), chi.URLParam(r, "name")); err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
