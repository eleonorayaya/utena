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
	storeOK atomic.Bool
}

func NewController(service *Service, logger *slog.Logger) *Controller {
	c := &Controller{service: service, logger: logger}
	c.workOK.Store(true)
	c.storeOK.Store(true)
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
	c.track(r, &c.workOK, "work service", report.Work)
	c.track(r, &c.storeOK, "artifact store", report.Artifacts)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(report)
}

func (c *Controller) track(r *http.Request, last *atomic.Bool, what string, report *WorkReport) {
	ok := report == nil
	if last.Swap(ok) == ok {
		return
	}
	if ok {
		c.logger.InfoContext(r.Context(), what+" ready again")
		return
	}
	c.logger.WarnContext(r.Context(), what+" not ready", "detail", report.Detail, "cause", report.Cause)
}
