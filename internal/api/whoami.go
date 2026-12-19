package api

import (
	"context"
	"net/http"
)

// WhoamiResponse is GET /whoami: the caller as the server identifies them, person:NAME or WS.NAME.
type WhoamiResponse struct {
	Principal string `json:"principal"`
}

func (c *Client) Whoami(ctx context.Context) (WhoamiResponse, error) {
	var out WhoamiResponse
	err := c.do(ctx, http.MethodGet, "/whoami", nil, &out)
	return out, err
}
