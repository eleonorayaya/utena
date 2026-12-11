package roster

import (
	"encoding/json"
	"errors"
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
	r.Post("/workspaces", c.CreateWorkspace)
	r.Get("/workspaces", c.ListWorkspaces)
	r.Get("/workspaces/{workspace}", c.GetWorkspace)
	r.Delete("/workspaces/{workspace}", c.DeleteWorkspace)
	r.Post("/workspaces/{workspace}/agents", c.CreateAgent)
	r.Get("/workspaces/{workspace}/agents", c.ListAgents)
	r.Delete("/workspaces/{workspace}/agents/{agent}", c.DeleteAgent)
	r.Put("/workspaces/{workspace}/agents/{agent}/session", c.RecordSession)
	r.Post("/agent-token", c.AgentToken)
	return r
}

func (c *Controller) fail(w http.ResponseWriter, r *http.Request, err error) {
	apperror.Render(r.Context(), c.logger, w, err)
}

func (c *Controller) decode(w http.ResponseWriter, r *http.Request, into any, want string) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		c.fail(w, r, apperror.New(apperror.Invalid, want))
		return false
	}
	return true
}

func (c *Controller) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var req api.CreateWorkspaceRequest
	if !c.decode(w, r, &req, "request body must be a JSON object with name and host") {
		return
	}
	ws, err := c.service.CreateWorkspace(r.Context(), req.Name, req.Host)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.WorkspaceResponse{Workspace: ws})
}

func (c *Controller) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := c.service.ListWorkspaces(r.Context())
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.WorkspaceListResponse{Workspaces: list})
}

func (c *Controller) GetWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, err := c.service.GetWorkspace(r.Context(), chi.URLParam(r, "workspace"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.WorkspaceResponse{Workspace: ws})
}

func (c *Controller) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	if err := c.service.DeleteWorkspace(r.Context(), chi.URLParam(r, "workspace")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *Controller) CreateAgent(w http.ResponseWriter, r *http.Request) {
	var req api.CreateAgentRequest
	if !c.decode(w, r, &req, "request body must be a JSON object with name, kind and optional conversation_id and launch") {
		return
	}
	agent, err := c.service.CreateAgent(r.Context(), chi.URLParam(r, "workspace"), req)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.AgentResponse{Agent: agent})
}

func (c *Controller) AgentToken(w http.ResponseWriter, r *http.Request) {
	var req api.AgentTokenRequest
	if !c.decode(w, r, &req, "request body must be a JSON object with session_id") {
		return
	}
	out, err := c.service.AgentToken(r.Context(), req.SessionID)
	if err != nil {
		var app *apperror.Error
		if errors.As(err, &app) && app.Category == apperror.NotFound {
			c.logger.InfoContext(r.Context(), "agent token: session is not an agent's")
		}
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

// RecordSession is for the CLI that launches an agent. An agent may not record: it would take over another's session.
func (c *Controller) RecordSession(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(api.CallerHeader) != "" {
		c.fail(w, r, apperror.New(apperror.Forbidden, "an agent may not record a session"))
		return
	}
	var req api.RecordSessionRequest
	if !c.decode(w, r, &req, "request body must be a JSON object with session_id") {
		return
	}
	if err := c.service.RecordSession(r.Context(), chi.URLParam(r, "workspace"), chi.URLParam(r, "agent"), req.SessionID); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *Controller) ListAgents(w http.ResponseWriter, r *http.Request) {
	list, err := c.service.ListAgents(r.Context(), chi.URLParam(r, "workspace"))
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.AgentListResponse{Agents: list})
}

func (c *Controller) DeleteAgent(w http.ResponseWriter, r *http.Request) {
	if err := c.service.DeleteAgent(r.Context(), chi.URLParam(r, "workspace"), chi.URLParam(r, "agent")); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
