package api

import (
	"context"
	"net/http"
	"net/url"
)

type Grant struct {
	ID    string `json:"id"`
	Grant string `json:"grant"`
	To    string `json:"to"`
	By    string `json:"by"`
	From  string `json:"from"`
}

type NewGrantRequest struct {
	Principal string `json:"principal"`
	Grant     string `json:"grant"`
}

type GrantResponse struct {
	Grant Grant `json:"grant"`
}

type ListGrantsResponse struct {
	Grants []Grant `json:"grants"`
}

func (c *Client) AddGrant(ctx context.Context, principal, grant string) (Grant, error) {
	var out GrantResponse
	err := c.do(ctx, http.MethodPost, "/grants", NewGrantRequest{Principal: principal, Grant: grant}, &out)
	return out.Grant, err
}

func (c *Client) ListGrants(ctx context.Context, to, by string) ([]Grant, error) {
	q := url.Values{}
	if to != "" {
		q.Set("to", to)
	}
	if by != "" {
		q.Set("by", by)
	}
	path := "/grants"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var out ListGrantsResponse
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Grants, nil
}

func (c *Client) RemoveGrant(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/grants/"+url.PathEscape(id), nil, nil)
}
