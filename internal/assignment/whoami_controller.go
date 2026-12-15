package assignment

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/render"
)

type WhoamiController struct {
	service *Service
	logger  *slog.Logger
}

func NewWhoamiController(service *Service, logger *slog.Logger) *WhoamiController {
	return &WhoamiController{service: service, logger: logger}
}

func (c *WhoamiController) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/whoami", c.Get)
	return r
}

func (c *WhoamiController) Get(w http.ResponseWriter, r *http.Request) {
	who, err := c.service.Caller(r.Context(), r.Header.Get(api.CallerHeader))
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	render.JSON(w, http.StatusOK, api.WhoamiResponse{Principal: c.service.DisplayName(who.Actor)})
}
