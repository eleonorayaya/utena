package artifact

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/render"
)

const maxCommentBody = 1 << 20

func (c *Controller) decode(w http.ResponseWriter, r *http.Request, into any, shape string) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCommentBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		c.fail(w, r, apperror.New(apperror.Invalid, "the body must be a JSON object with "+shape))
		return false
	}
	return true
}

func (c *Controller) number(w http.ResponseWriter, r *http.Request) (int, bool) {
	n, err := strconv.Atoi(chi.URLParam(r, "n"))
	if err != nil || n < 1 {
		c.fail(w, r, apperror.New(apperror.Invalid, "the comment number must be a positive integer"))
		return 0, false
	}
	return n, true
}

// resolveList is the comment numbers of the resolve query, as in resolve=1,2.
func resolveList(r *http.Request) ([]int, error) {
	raw := r.URL.Query().Get("resolve")
	if raw == "" {
		return nil, nil
	}
	var out []int
	for _, part := range strings.Split(raw, ",") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 {
			return nil, apperror.New(apperror.Invalid, "resolve takes comment numbers, as in resolve=1,2")
		}
		out = append(out, n)
	}
	return out, nil
}

func (c *Controller) ListComments(w http.ResponseWriter, r *http.Request) {
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	version, ok := c.version(w, r)
	if !ok {
		return
	}
	out, err := c.service.Comments(r.Context(), who, chi.URLParam(r, "id"), chi.URLParam(r, "name"), version)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, api.CommentListResponse{Comments: out})
}

func (c *Controller) AddComment(w http.ResponseWriter, r *http.Request) {
	var req api.NewCommentRequest
	if !c.decode(w, r, &req, "line_from, line_to, body and optionally version") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	out, err := c.service.AddComment(r.Context(), who, chi.URLParam(r, "id"), chi.URLParam(r, "name"), req.Version, req.LineFrom, req.LineTo, req.Body)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, out)
}

func (c *Controller) Reply(w http.ResponseWriter, r *http.Request) {
	var req api.CommentBodyRequest
	if !c.decode(w, r, &req, "body") {
		return
	}
	n, ok := c.number(w, r)
	if !ok {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	out, err := c.service.Reply(r.Context(), who, chi.URLParam(r, "id"), n, req.Body)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, out)
}

func (c *Controller) EditComment(w http.ResponseWriter, r *http.Request) {
	var req api.CommentBodyRequest
	if !c.decode(w, r, &req, "body") {
		return
	}
	n, ok := c.number(w, r)
	if !ok {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	out, err := c.service.EditComment(r.Context(), who, chi.URLParam(r, "id"), n, req.Body)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

func (c *Controller) DeleteComment(w http.ResponseWriter, r *http.Request) {
	n, ok := c.number(w, r)
	if !ok {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	if err := c.service.DeleteComment(r.Context(), who, chi.URLParam(r, "id"), n); err != nil {
		c.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *Controller) ResolveComment(w http.ResponseWriter, r *http.Request) { c.resolved(w, r, true) }

func (c *Controller) ReopenComment(w http.ResponseWriter, r *http.Request) { c.resolved(w, r, false) }

func (c *Controller) resolved(w http.ResponseWriter, r *http.Request, resolve bool) {
	n, ok := c.number(w, r)
	if !ok {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	run := c.service.ReopenComment
	if resolve {
		run = c.service.ResolveComment
	}
	out, err := run(r.Context(), who, chi.URLParam(r, "id"), n)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusOK, out)
}

func (c *Controller) SendReview(w http.ResponseWriter, r *http.Request) {
	var req api.ReviewRequest
	if !c.decode(w, r, &req, "body and send_back") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	out, err := c.service.SendReview(r.Context(), who, chi.URLParam(r, "id"), req.Body, req.SendBack)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, out)
}
