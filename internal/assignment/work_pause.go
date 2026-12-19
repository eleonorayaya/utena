package assignment

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/render"
	"github.com/eleonorayaya/utena/internal/work"
)

func (s *Service) Pause(ctx context.Context, c Caller, id, text string) (string, error) {
	if err := s.PermitWork(ctx, c, "pause", id); err != nil {
		return "", err
	}
	gate, err := s.work.Pause(ctx, c.Actor, id, text)
	return gate, work.AppError(err)
}

func (s *Service) Resume(ctx context.Context, c Caller, id, reason string) error {
	if err := s.PermitWork(ctx, c, "resume", id); err != nil {
		return err
	}
	return work.AppError(s.work.Resume(ctx, c.Actor, id, reason))
}

func (c *WorkController) Pause(w http.ResponseWriter, r *http.Request) {
	var req api.WorkPauseRequest
	if !c.decode(w, r, &req, "text") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	id, err := c.service.Pause(r.Context(), who, chi.URLParam(r, "id"), req.Text)
	if err != nil {
		c.fail(w, r, err)
		return
	}
	render.JSON(w, http.StatusCreated, api.WorkIDResponse{ID: id})
}

func (c *WorkController) Resume(w http.ResponseWriter, r *http.Request) {
	var req api.WorkResumeRequest
	if !c.decode(w, r, &req, "optionally reason") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.Resume(r.Context(), who, chi.URLParam(r, "id"), req.Reason))
}
