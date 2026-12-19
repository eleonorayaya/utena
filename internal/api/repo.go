package api

import (
	"context"
	"net/http"
	"net/url"
)

type Repo struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type AddRepoRequest struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type RepoResponse struct {
	Repo Repo `json:"repo"`
}

type ListReposResponse struct {
	Repos []Repo `json:"repos"`
}

func (c *Client) AddRepo(ctx context.Context, name, repoURL string) (Repo, error) {
	var out RepoResponse
	err := c.do(ctx, http.MethodPost, "/repos", AddRepoRequest{Name: name, URL: repoURL}, &out)
	return out.Repo, err
}

func (c *Client) ListRepos(ctx context.Context) ([]Repo, error) {
	var out ListReposResponse
	if err := c.do(ctx, http.MethodGet, "/repos", nil, &out); err != nil {
		return nil, err
	}
	return out.Repos, nil
}

func (c *Client) RemoveRepo(ctx context.Context, name string) error {
	return c.do(ctx, http.MethodDelete, "/repos/"+url.PathEscape(name), nil, nil)
}

func (c *Client) RecordCheckout(ctx context.Context, workspace, repo string) (Repo, error) {
	var out RepoResponse
	err := c.do(ctx, http.MethodPut, "/workspaces/"+url.PathEscape(workspace)+"/checkouts/"+url.PathEscape(repo), nil, &out)
	return out.Repo, err
}

func (c *Client) ClearCheckouts(ctx context.Context, workspace string) error {
	return c.do(ctx, http.MethodDelete, "/workspaces/"+url.PathEscape(workspace)+"/checkouts", nil, nil)
}
