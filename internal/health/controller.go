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
	ready   []lastState
}

// lastState is whether a probe was ready on the last check, so only a change is logged.
type lastState struct {
	name string
	ok   *atomic.Bool
}

func NewController(service *Service, logger *slog.Logger) *Controller {
	c := &Controller{service: service, logger: logger}
	for _, name := range service.Names() {
		ok := &atomic.Bool{}
		ok.Store(true)
		c.ready = append(c.ready, lastState{name: name, ok: ok})
	}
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
	down := map[string]ProbeReport{}
	for _, d := range report.Down {
		down[d.Name] = d
	}
	for _, last := range c.ready {
		d, isDown := down[last.name]
		if last.ok.Swap(!isDown) != isDown {
			continue
		}
		if isDown {
			c.logger.WarnContext(r.Context(), last.name+" not ready", "detail", d.Detail, "cause", d.Cause)
		} else {
			c.logger.InfoContext(r.Context(), last.name+" ready again")
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(report)
}
