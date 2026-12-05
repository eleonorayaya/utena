package health

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/eleonorayaya/utena/internal/apperror"
)

type Controller struct {
	service *Service
	logger  *slog.Logger
}

func NewController(service *Service, logger *slog.Logger) *Controller {
	return &Controller{service: service, logger: logger}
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
	if report.Work != nil {
		c.logger.WarnContext(r.Context(), "work service not ready", "detail", report.Work.Detail)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(report)
}
