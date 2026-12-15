package assignment

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/render"
)

type WorkController struct {
	service *Service
	logger  *slog.Logger
}

func NewWorkController(service *Service, logger *slog.Logger) *WorkController {
	return &WorkController{service: service, logger: logger}
}

func (c *WorkController) Routes() chi.Router {
	r := chi.NewRouter()
	r.Post("/work", c.Create)
	r.Get("/work", c.List)
	r.Get("/whoami", c.Whoami)
	r.Post("/work/take", c.TakeNext)
	r.Get("/work/{id}", c.Show)
	r.Get("/work/{id}/brief", c.Brief)
	r.Post("/work/{id}/notes", c.Note)
	r.Put("/work/{id}/notes/{n}", c.EditNote)
	r.Delete("/work/{id}/notes/{n}", c.RemoveNote)
	r.Post("/work/{id}/tags", c.AddTags)
	r.Delete("/work/{id}/tags/{tag}", c.RemoveTag)
	r.Post("/work/{id}/title", c.Retitle)
	r.Post("/work/{id}/text", c.SetText)
	r.Post("/work/{id}/links", c.EditLinks)
	r.Post("/work/{id}/waits", c.Wait)
	r.Post("/work/{id}/pause", c.Pause)
	r.Post("/work/{id}/resume", c.Resume)
	r.Post("/work/{id}/after", c.AddAfter)
	r.Delete("/work/{id}/after/{dep}", c.RemoveAfter)
	r.Post("/work/{id}/close", c.Close)
	r.Post("/work/{id}/cancel", c.Cancel)
	r.Post("/work/{id}/done", c.Done)
	r.Post("/work/{id}/approve", c.Approve)
	r.Post("/work/{id}/send-back", c.SendBack)
	r.Post("/work/{id}/move", c.Move)
	r.Post("/work/{id}/assign", c.Assign)
	r.Post("/work/{id}/release", c.Release)
	r.Post("/work/{id}/unassign", c.Unassign)
	r.Post("/work/{id}/take", c.Take)
	r.Get("/workspaces/{workspace}/claims", c.Claims)
	r.Post("/workspaces/{workspace}/release", c.ReleaseWorkspace)
	r.Post("/workspaces/{workspace}/agents/{agent}/release", c.ReleaseAgent)
	r.Post("/workspaces/{workspace}/agents/{agent}/stuck", c.Stuck)
	return r
}

func (c *WorkController) fail(w http.ResponseWriter, r *http.Request, err error) {
	var app *apperror.Error
	if errors.As(err, &app) && app.Category == apperror.Unauthorized {
		c.logger.WarnContext(r.Context(), "request rejected", "method", r.Method, "path", r.URL.Path, "reason", app.Message)
	}
	apperror.Render(r.Context(), c.logger, w, err)
}

func (c *WorkController) caller(w http.ResponseWriter, r *http.Request) (Caller, bool) {
	who, err := c.service.Caller(r.Context(), r.Header.Get(api.CallerHeader))
	if err != nil {
		c.fail(w, r, err)
		return Caller{}, false
	}
	return who, true
}

func (c *WorkController) decode(w http.ResponseWriter, r *http.Request, into any, shape string) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		c.fail(w, r, apperror.New(apperror.Invalid, "the body must be a JSON object with "+shape))
		return false
	}
	return true
}

func queryFlag(q url.Values, name string) bool { return q.Get(name) == "true" }

func (c *WorkController) Create(w http.ResponseWriter, r *http.Request) {
	var req api.NewWorkRequest
	if !c.decode(w, r, &req, "title and optionally project, parent, after, tags and links") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	id, err := c.service.New(r.Context(), who, req)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.WorkIDResponse{ID: id})
}

func (c *WorkController) List(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	query := api.WorkQuery{Project: q.Get("project"), Tags: q["tag"], Ready: queryFlag(q, "ready"), Blocked: queryFlag(q, "blocked"), Mine: queryFlag(q, "mine"), All: queryFlag(q, "all"), Assignee: q.Get("assignee"), Approver: q.Get("approver"), Creator: q.Get("creator"), Done: q.Get("done") == "1"}
	out, err := c.service.ListWork(r.Context(), who, query)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

func (c *WorkController) Show(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	out, err := c.service.Show(r.Context(), who, chi.URLParam(r, "id"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

func (c *WorkController) Whoami(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	render.JSON(w, http.StatusOK, api.WhoamiResponse{Principal: c.service.DisplayName(who.Actor)})
}

func (c *WorkController) Brief(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	out, err := c.service.Brief(r.Context(), who, chi.URLParam(r, "id"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

func (c *WorkController) done(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *WorkController) feedback(w http.ResponseWriter, r *http.Request, run func(ctx context.Context, who Caller, id, reason string) error) {
	var req api.WorkFeedbackRequest
	if !c.decode(w, r, &req, "an optional reason") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, run(r.Context(), who, chi.URLParam(r, "id"), req.Reason))
}

func (c *WorkController) Done(w http.ResponseWriter, r *http.Request) {
	c.feedback(w, r, c.service.Done)
}

func (c *WorkController) Approve(w http.ResponseWriter, r *http.Request) {
	c.feedback(w, r, c.service.Approve)
}

func (c *WorkController) SendBack(w http.ResponseWriter, r *http.Request) {
	c.feedback(w, r, c.service.SendBack)
}

func (c *WorkController) Note(w http.ResponseWriter, r *http.Request) {
	var req api.WorkNoteRequest
	if !c.decode(w, r, &req, "text") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.Note(r.Context(), who, chi.URLParam(r, "id"), req.Text))
}

func (c *WorkController) changeNote(w http.ResponseWriter, r *http.Request, text *string) {
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil {
		c.fail(w, r, apperror.New(apperror.Invalid, "the note number must be a number"))
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.EditNote(r.Context(), who, chi.URLParam(r, "id"), n, text))
}

func (c *WorkController) EditNote(w http.ResponseWriter, r *http.Request) {
	var req api.WorkNoteRequest
	if !c.decode(w, r, &req, "text") {
		return
	}
	c.changeNote(w, r, &req.Text)
}

func (c *WorkController) RemoveNote(w http.ResponseWriter, r *http.Request) {
	c.changeNote(w, r, nil)
}

func (c *WorkController) AddTags(w http.ResponseWriter, r *http.Request) {
	var req api.WorkTagsRequest
	if !c.decode(w, r, &req, "tags") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.Tag(r.Context(), who, chi.URLParam(r, "id"), req.Tags, false))
}

func (c *WorkController) RemoveTag(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.Tag(r.Context(), who, chi.URLParam(r, "id"), []string{chi.URLParam(r, "tag")}, true))
}

func (c *WorkController) Retitle(w http.ResponseWriter, r *http.Request) {
	var req api.WorkTitleRequest
	if !c.decode(w, r, &req, "title") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.Retitle(r.Context(), who, chi.URLParam(r, "id"), req.Title))
}

func (c *WorkController) SetText(w http.ResponseWriter, r *http.Request) {
	var req api.WorkTextRequest
	if !c.decode(w, r, &req, "description and/or acceptance") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.SetText(r.Context(), who, chi.URLParam(r, "id"), req))
}

func (c *WorkController) Wait(w http.ResponseWriter, r *http.Request) {
	var req api.WorkWaitRequest
	if !c.decode(w, r, &req, "text and optionally link") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	id, err := c.service.Wait(r.Context(), who, chi.URLParam(r, "id"), req)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.WorkIDResponse{ID: id})
}

func (c *WorkController) AddAfter(w http.ResponseWriter, r *http.Request) {
	var req api.WorkAfterRequest
	if !c.decode(w, r, &req, "after") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.AddAfter(r.Context(), who, chi.URLParam(r, "id"), req.After))
}

func (c *WorkController) RemoveAfter(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.RemoveAfter(r.Context(), who, chi.URLParam(r, "id"), chi.URLParam(r, "dep")))
}

func (c *WorkController) Close(w http.ResponseWriter, r *http.Request) {
	var req api.WorkCloseRequest
	if !c.decode(w, r, &req, "optionally reason and force") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.Close(r.Context(), who, chi.URLParam(r, "id"), req.Reason, req.Force))
}

func (c *WorkController) Cancel(w http.ResponseWriter, r *http.Request) {
	var req api.WorkCancelRequest
	if !c.decode(w, r, &req, "optionally reason") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.Cancel(r.Context(), who, chi.URLParam(r, "id"), req.Reason))
}

func (c *WorkController) Move(w http.ResponseWriter, r *http.Request) {
	var req api.WorkMoveRequest
	if !c.decode(w, r, &req, "project") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.Move(r.Context(), who, chi.URLParam(r, "id"), req.Project))
}

func (c *WorkController) Assign(w http.ResponseWriter, r *http.Request) {
	var req api.WorkAssignRequest
	if !c.decode(w, r, &req, "workspace and optionally agent, or person") {
		return
	}
	if req.Person != "" {
		if req.Workspace != "" || req.Agent != "" {
			c.fail(w, r, apperror.New(apperror.Invalid, "give a person or a workspace, not both"))
			return
		}
		who, ok := c.caller(w, r)
		if !ok {
			return
		}
		c.done(w, r, c.service.AssignPerson(r.Context(), who, chi.URLParam(r, "id"), req.Person))
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.AssignWork(r.Context(), who, chi.URLParam(r, "id"), req.Workspace, req.Agent))
}

func (c *WorkController) Release(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.ReleaseWork(r.Context(), who, chi.URLParam(r, "id")))
}

func (c *WorkController) Unassign(w http.ResponseWriter, r *http.Request) {
	var req api.WorkUnassignRequest
	if !c.decode(w, r, &req, `"reason"`) {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.UnassignWork(r.Context(), who, chi.URLParam(r, "id"), req.Reason))
}

func (c *WorkController) Take(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	it, err := c.service.Take(r.Context(), who, chi.URLParam(r, "id"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.WorkTakeResponse{Items: []api.WorkItem{it}})
}

func (c *WorkController) TakeNext(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	list, err := c.service.TakeNext(r.Context(), who)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.WorkTakeResponse{Items: list})
}

func (c *WorkController) Claims(w http.ResponseWriter, r *http.Request) {
	out, err := c.service.Claims(r.Context(), chi.URLParam(r, "workspace"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

func (c *WorkController) ReleaseWorkspace(w http.ResponseWriter, r *http.Request) {
	c.done(w, r, c.service.ReleaseWorkspace(r.Context(), chi.URLParam(r, "workspace")))
}

func (c *WorkController) ReleaseAgent(w http.ResponseWriter, r *http.Request) {
	c.done(w, r, c.service.ReleaseAgent(r.Context(), chi.URLParam(r, "workspace"), chi.URLParam(r, "agent")))
}

func (c *WorkController) Stuck(w http.ResponseWriter, r *http.Request) {
	var req api.StuckRequest
	if !c.decode(w, r, &req, "message") {
		return
	}
	tagged, err := c.service.MarkStuck(r.Context(), chi.URLParam(r, "workspace"), chi.URLParam(r, "agent"), req.Message)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.StuckResponse{Tagged: tagged})
}
