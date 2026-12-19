package api

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// Comment is a thread: its first comment, where it sits, and its replies.
type Comment struct {
	Number     int              `json:"number"`
	Artifact   string           `json:"artifact"`
	Version    int              `json:"version"`
	LineFrom   int              `json:"line_from"`
	LineTo     int              `json:"line_to"`
	Quote      string           `json:"quote"`
	Author     string           `json:"author"`
	Body       string           `json:"body"`
	CreatedAt  time.Time        `json:"created_at"`
	Sent       bool             `json:"sent"`
	Outdated   bool             `json:"outdated"`
	CurVersion int              `json:"cur_version"`
	CurFrom    *int             `json:"cur_from,omitempty"`
	CurTo      *int             `json:"cur_to,omitempty"`
	Resolved   *CommentResolved `json:"resolved"`
	Review     *int             `json:"review"`
	Replies    []CommentReply   `json:"replies"`
}

// LinesIn is the lines the comment covers in version v of its artifact; false when it has none there, which is when
// it is outdated there.
func (c Comment) LinesIn(v int) (from, to int, ok bool) {
	switch {
	case c.Version == v:
		return c.LineFrom, c.LineTo, true
	case c.CurVersion == v && c.CurFrom != nil && c.CurTo != nil:
		return *c.CurFrom, *c.CurTo, true
	}
	return 0, 0, false
}

type CommentResolved struct {
	By string    `json:"by"`
	In int       `json:"in"`
	At time.Time `json:"at"`
}

type CommentReply struct {
	Number    int       `json:"number"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// ReviewResult is a sent review: its number, the numbers of the comments it sent, and whether it sent the item back.
type ReviewResult struct {
	Number   int   `json:"number"`
	Comments []int `json:"comments"`
	SentBack bool  `json:"sent_back"`
}

type CommentListResponse struct {
	Comments []Comment `json:"comments"`
}

// NewCommentRequest is a draft comment on lines LineFrom..LineTo of a version (0 is the latest) of an artifact.
type NewCommentRequest struct {
	Version  int    `json:"version,omitempty"`
	LineFrom int    `json:"line_from"`
	LineTo   int    `json:"line_to"`
	Body     string `json:"body"`
}

type CommentBodyRequest struct {
	Body string `json:"body"`
}

type ReviewRequest struct {
	Body     string `json:"body"`
	SendBack bool   `json:"send_back"`
}

func commentsPath(id string) string { return workItemPath(id) + "/comments" }

func commentPath(id string, n int) string { return commentsPath(id) + "/" + strconv.Itoa(n) }

// ListComments lists the comments on a version of an artifact (0 the latest), or with no name on the latest version of every artifact.
func (c *Client) ListComments(ctx context.Context, id, name string, version int) ([]Comment, error) {
	path := commentsPath(id)
	if name != "" {
		path = artifactPath(id, name) + "/comments"
	}
	var out CommentListResponse
	err := c.do(ctx, http.MethodGet, path+versionQuery(version), nil, &out)
	return out.Comments, err
}

func (c *Client) AddComment(ctx context.Context, id, name string, req NewCommentRequest) (Comment, error) {
	var out Comment
	err := c.do(ctx, http.MethodPost, artifactPath(id, name)+"/comments", req, &out)
	return out, err
}

func (c *Client) ReplyComment(ctx context.Context, id string, n int, body string) (CommentReply, error) {
	var out CommentReply
	err := c.do(ctx, http.MethodPost, commentPath(id, n)+"/replies", CommentBodyRequest{Body: body}, &out)
	return out, err
}

func (c *Client) EditComment(ctx context.Context, id string, n int, body string) (Comment, error) {
	var out Comment
	err := c.do(ctx, http.MethodPatch, commentPath(id, n), CommentBodyRequest{Body: body}, &out)
	return out, err
}

func (c *Client) DeleteComment(ctx context.Context, id string, n int) error {
	return c.do(ctx, http.MethodDelete, commentPath(id, n), nil, nil)
}

func (c *Client) ResolveComment(ctx context.Context, id string, n int) (Comment, error) {
	var out Comment
	err := c.do(ctx, http.MethodPost, commentPath(id, n)+"/resolve", nil, &out)
	return out, err
}

func (c *Client) ReopenComment(ctx context.Context, id string, n int) (Comment, error) {
	var out Comment
	err := c.do(ctx, http.MethodPost, commentPath(id, n)+"/reopen", nil, &out)
	return out, err
}

func (c *Client) SendReview(ctx context.Context, id, body string, sendBack bool) (ReviewResult, error) {
	var out ReviewResult
	err := c.do(ctx, http.MethodPost, workItemPath(id)+"/reviews", ReviewRequest{Body: body, SendBack: sendBack}, &out)
	return out, err
}
