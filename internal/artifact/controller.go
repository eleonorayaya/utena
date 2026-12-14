package artifact

import (
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/assignment"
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
	r.Get("/work/{id}/artifacts", c.List)
	r.Post("/work/{id}/artifacts/{name}", c.Add)
	r.Get("/work/{id}/artifacts/{name}", c.Show)
	r.Get("/work/{id}/artifacts/{name}/content", c.Content)
	r.Delete("/work/{id}/artifacts/{name}", c.Remove)
	r.Get("/work/{id}/artifacts/{name}/comments", c.ListComments)
	r.Post("/work/{id}/artifacts/{name}/comments", c.AddComment)
	r.Get("/work/{id}/comments", c.ListComments)
	r.Post("/work/{id}/comments/{n}/replies", c.Reply)
	r.Post("/work/{id}/comments/{n}/resolve", c.ResolveComment)
	r.Post("/work/{id}/comments/{n}/reopen", c.ReopenComment)
	r.Patch("/work/{id}/comments/{n}", c.EditComment)
	r.Delete("/work/{id}/comments/{n}", c.DeleteComment)
	r.Post("/work/{id}/reviews", c.SendReview)
	return r
}

func (c *Controller) fail(w http.ResponseWriter, r *http.Request, err error) {
	apperror.Render(r.Context(), c.logger, w, err)
}

func (c *Controller) caller(w http.ResponseWriter, r *http.Request) (assignment.Caller, bool) {
	who, err := c.service.Caller(r.Context(), r.Header.Get(api.CallerHeader))
	if err != nil {
		c.fail(w, r, err)
		return assignment.Caller{}, false
	}
	return who, true
}

func (c *Controller) version(w http.ResponseWriter, r *http.Request) (int, bool) {
	v := r.URL.Query().Get("version")
	if v == "" {
		return 0, true
	}
	n, err := api.ParseVersion(v)
	if err != nil {
		c.fail(w, r, apperror.New(apperror.Invalid, err.Error()))
		return 0, false
	}
	return n, true
}

func (c *Controller) Add(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	resolve, err := resolveList(r)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	out, err := c.service.Add(r.Context(), who, chi.URLParam(r, "id"), chi.URLParam(r, "name"), r.Header.Get("Content-Type"), r.ContentLength, r.Body, resolve)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.ArtifactResponse{Artifact: out})
}

func (c *Controller) List(w http.ResponseWriter, r *http.Request) {
	if _, ok := c.caller(w, r); !ok {
		return
	}
	out, err := c.service.List(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.ArtifactListResponse{Artifacts: out})
}

func (c *Controller) Show(w http.ResponseWriter, r *http.Request) {
	if _, ok := c.caller(w, r); !ok {
		return
	}
	out, err := c.service.Versions(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "name"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

func (c *Controller) Content(w http.ResponseWriter, r *http.Request) {
	if _, ok := c.caller(w, r); !ok {
		return
	}
	version, ok := c.version(w, r)
	if !ok {
		return
	}
	a, body, err := c.service.Open(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "name"), version)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	defer func() { _ = body.Close() }()
	h := w.Header()
	h.Set("Content-Type", a.ContentType)
	h.Set("Content-Length", strconv.FormatInt(a.Size, 10))
	h.Set("Content-Disposition", `attachment; filename="`+a.Name+`"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	h.Set("ETag", `"`+a.SHA256+`"`)
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, body); err != nil {
		c.logger.WarnContext(r.Context(), "artifact body cut short", "item", a.Item, "name", a.Name, "version", a.Version, "error", err)
	}
}

func (c *Controller) Remove(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	version, ok := c.version(w, r)
	if !ok {
		return
	}
	if err := c.service.Remove(r.Context(), who, chi.URLParam(r, "id"), chi.URLParam(r, "name"), version); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
