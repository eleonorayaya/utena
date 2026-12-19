package api

import (
	"context"
	"net/http"
	"net/url"
)

func workspacePath(name string) string { return "/workspaces/" + url.PathEscape(name) }

func (c *Client) AddWorkspace(ctx context.Context, name, host string) (Workspace, error) {
	var out WorkspaceResponse
	err := c.do(ctx, http.MethodPost, "/workspaces", CreateWorkspaceRequest{Name: name, Host: host}, &out)
	return out.Workspace, err
}

func (c *Client) GetWorkspace(ctx context.Context, name string) (Workspace, error) {
	var out WorkspaceResponse
	err := c.do(ctx, http.MethodGet, workspacePath(name), nil, &out)
	return out.Workspace, err
}

func (c *Client) ListWorkspaces(ctx context.Context) ([]Workspace, error) {
	var out WorkspaceListResponse
	if err := c.do(ctx, http.MethodGet, "/workspaces", nil, &out); err != nil {
		return nil, err
	}
	return out.Workspaces, nil
}

func (c *Client) RemoveWorkspace(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodDelete, workspacePath(name), nil, nil)
}

func (c *Client) AddAgent(ctx context.Context, workspace string, agent CreateAgentRequest) (Agent, error) {
	var out AgentResponse
	err := c.do(ctx, http.MethodPost, workspacePath(workspace)+"/agents", agent, &out)
	return out.Agent, err
}

func (c *Client) ListAgents(ctx context.Context, workspace string) ([]Agent, error) {
	var out AgentListResponse
	if err := c.do(ctx, http.MethodGet, workspacePath(workspace)+"/agents", nil, &out); err != nil {
		return nil, err
	}
	return out.Agents, nil
}

// AgentToken is the token of the agent that holds sessionID; a 404 means no agent does.
func (c *Client) AgentToken(ctx context.Context, sessionID string) (AgentTokenResponse, error) {
	var out AgentTokenResponse
	err := c.do(ctx, http.MethodPost, "/agent-token", AgentTokenRequest{SessionID: sessionID}, &out)
	return out, err
}

// RecordAgentSession replaces the session id the server holds for the agent.
func (c *Client) RecordAgentSession(ctx context.Context, workspace, name, sessionID string) error {
	return c.do(ctx, http.MethodPut, workspacePath(workspace)+"/agents/"+url.PathEscape(name)+"/session", RecordSessionRequest{SessionID: sessionID}, nil)
}

func (c *Client) RemoveAgent(ctx context.Context, workspace, name string) error {
	return c.do(ctx, http.MethodDelete, workspacePath(workspace)+"/agents/"+url.PathEscape(name), nil, nil)
}
