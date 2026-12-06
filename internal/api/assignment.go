package api

import (
	"context"
	"net/http"
	"net/url"
)

type Goal struct {
	ID      string `json:"id"`
	Project string `json:"project"`
}

type GoalHolder struct {
	ID        string `json:"id"`
	Project   string `json:"project"`
	Workspace string `json:"workspace"`
}

type GoalProjectRequest struct {
	Project string `json:"project"`
}

type GoalListResponse struct {
	Goals []Goal `json:"goals"`
}

type GoalHolderResponse struct {
	Goal GoalHolder `json:"goal"`
}

func workspaceGoalPath(workspace, id string) string {
	return workspacePath(workspace) + "/goals/" + url.PathEscape(id)
}

func (c *Client) AssignGoal(ctx context.Context, workspace, id, project string) error {
	return c.do(ctx, http.MethodPut, workspaceGoalPath(workspace, id), GoalProjectRequest{Project: project}, nil)
}

func (c *Client) ReleaseGoal(ctx context.Context, workspace, id string) error {
	return c.do(ctx, http.MethodDelete, workspaceGoalPath(workspace, id), nil, nil)
}

func (c *Client) ListGoals(ctx context.Context, workspace string) ([]Goal, error) {
	var out GoalListResponse
	if err := c.do(ctx, http.MethodGet, workspacePath(workspace)+"/goals", nil, &out); err != nil {
		return nil, err
	}
	return out.Goals, nil
}

func (c *Client) GoalHolder(ctx context.Context, host, id string) (GoalHolder, error) {
	path, err := hostPath(host)
	if err != nil {
		return GoalHolder{}, err
	}
	var out GoalHolderResponse
	err = c.do(ctx, http.MethodGet, path+"/goals/"+url.PathEscape(id), nil, &out)
	return out.Goal, err
}

func (c *Client) SetGoalProject(ctx context.Context, host, id, project string) error {
	path, err := hostPath(host)
	if err != nil {
		return err
	}
	return c.do(ctx, http.MethodPut, path+"/goals/"+url.PathEscape(id)+"/project", GoalProjectRequest{Project: project}, nil)
}
