package grant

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

type Resolve func(ctx context.Context, header string) (string, error)

// Report says which of today's needs are covered; the assignment service, which reads the work, makes it.
type Report func(ctx context.Context) (api.GrantCheckResponse, error)

type Controller struct {
	service *Service
	report  Report
	resolve Resolve
	logger  *slog.Logger
}

func NewController(service *Service, resolve Resolve, report Report, logger *slog.Logger) *Controller {
	return &Controller{service: service, resolve: resolve, report: report, logger: logger}
}

func (c *Controller) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/grants", c.Add)
	r.Get("/grants", c.List)
	r.Get("/grants/check", c.Check)
	r.Delete("/grants/{id}", c.Remove)
	return r
}

func (c *Controller) fail(w http.ResponseWriter, r *http.Request, err error) {
	apperror.Render(r.Context(), c.logger, w, err)
}

func (c *Controller) caller(w http.ResponseWriter, r *http.Request) (string, bool) {
	who, err := c.resolve(r.Context(), r.Header.Get(api.CallerHeader))
	if err != nil {
		c.fail(w, r, err)
		return "", false
	}
	return who, true
}

func (c *Controller) Add(w http.ResponseWriter, r *http.Request) {
	var req api.NewGrantRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		c.fail(w, r, apperror.New(apperror.Invalid, "the body must be a JSON object with principal and grant"))
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	g, err := c.service.Delegate(r.Context(), who, req.Principal, req.Grant)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.GrantResponse{Grant: g})
}

func (c *Controller) List(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	grants, err := c.service.List(r.Context(), who, q.Get("to"), q.Get("by"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.ListGrantsResponse{Grants: grants})
}

func (c *Controller) Check(w http.ResponseWriter, r *http.Request) {
	if _, ok := c.caller(w, r); !ok {
		return
	}
	out, err := c.report(r.Context())
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

func (c *Controller) Remove(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	if err := c.service.Remove(r.Context(), who, chi.URLParam(r, "id")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
