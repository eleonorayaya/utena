package health

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sync/atomic"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/apperror"
)

type Controller struct {
	service *Service
	logger  *slog.Logger
	workOK  atomic.Bool
}

func NewController(service *Service, logger *slog.Logger) *Controller {
	c := &Controller{service: service, logger: logger}
	c.workOK.Store(true)
	return c
}

func (c *Controller) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/healthz", c.Get)
	return r
}

func (c *Controller) Get(w http.ResponseWriter, r *http.Request) {
	report, err := c.service.Check(r.Context())
	if err != nil {
		apperror.Render(r.Context(), c.logger, w, err)
		return
	}
	if ok := report.Work == nil; c.workOK.Swap(ok) != ok {
		if ok {
			c.logger.InfoContext(r.Context(), "work service ready again")
		} else {
			c.logger.WarnContext(r.Context(), "work service not ready", "detail", report.Work.Detail, "cause", report.Work.Cause)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(report)
}
