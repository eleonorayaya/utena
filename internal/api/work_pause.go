package api

import (
	"context"
	"net/http"
)

// AwaitPause is the await kind of a pause: a wait put on any item by hand.
const AwaitPause = "pause"

type WorkPauseRequest struct {
	Text string `json:"text"`
}

type WorkResumeRequest struct {
	Reason string `json:"reason,omitempty"`
}

// PauseWork pauses a task or a goal and returns the id of the pause.
func (c *Client) PauseWork(ctx context.Context, id, text string) (string, error) {
	var out WorkIDResponse
	err := c.do(ctx, http.MethodPost, workItemPath(id)+"/pause", WorkPauseRequest{Text: text}, &out)
	return out.ID, err
}

func (c *Client) ResumeWork(ctx context.Context, id, reason string) error {
	return c.do(ctx, http.MethodPost, workItemPath(id)+"/resume", WorkResumeRequest{Reason: reason}, nil)
}
