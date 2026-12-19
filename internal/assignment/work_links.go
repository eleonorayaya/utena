package assignment

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/work"
)

func (s *Service) EditLinks(ctx context.Context, c Caller, id string, req api.WorkLinksRequest) error {
	if err := s.permit(ctx, c, "edit", id, workNeed("manage", id)); err != nil {
		return err
	}
	return work.AppError(s.work.EditLinks(ctx, c.Actor, id, req.Add, req.Remove))
}

func (c *WorkController) EditLinks(w http.ResponseWriter, r *http.Request) {
	var req api.WorkLinksRequest
	if !c.decode(w, r, &req, "add and remove, each a list of links") {
		return
	}
	who, ok := c.caller(w, r)
	if !ok {
		return
	}
	c.done(w, r, c.service.EditLinks(r.Context(), who, chi.URLParam(r, "id"), req))
}
