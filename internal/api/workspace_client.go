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

func (c *Client) RemoveAgent(ctx context.Context, workspace, name string) error {
	return c.do(ctx, http.MethodDelete, workspacePath(workspace)+"/agents/"+url.PathEscape(name), nil, nil)
}
