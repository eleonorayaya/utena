package api

import (
	"context"
	"net/url"
	"strings"
)

const WellKnownResource = "/.well-known/oauth-protected-resource"

type ResourceMetadata struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	BearerMethodsSupported []string `json:"bearer_methods_supported,omitempty"`
	UtenaClientID          *string  `json:"utena_client_id,omitempty"`
}

func WellKnownPath(resourceURL string) string {
	u, err := url.Parse(resourceURL)
	if err != nil {
		return WellKnownResource
	}
	return WellKnownResource + strings.TrimSuffix(u.EscapedPath(), "/")
}

func (c *Client) ResourceMetadata(ctx context.Context, path string) (ResourceMetadata, error) {
	var out ResourceMetadata
	if err := c.do(ctx, "GET", path, nil, &out); err != nil {
		return ResourceMetadata{}, err
	}
	return out, nil
}
