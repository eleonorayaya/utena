package health

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
)

type Probe interface {
	Ready(ctx context.Context) error
}

type ProbeFunc func(ctx context.Context) error

func (f ProbeFunc) Ready(ctx context.Context) error { return f(ctx) }

// Check is one dependency /healthz probes, in order. A Required one that fails makes the whole
// check fail (503) and the checks after it are not run; any other is reported under Name in the
// body and leaves the status at 200.
type Check struct {
	Name     string
	Probe    Probe
	Required bool
}

// Database is the required check of the record database, run first.
func Database(db *database.DB) Check {
	return Check{Name: "database", Probe: ProbeFunc(db.Ping), Required: true}
}

type Service struct {
	checks []Check
}

func NewService(checks ...Check) *Service {
	return &Service{checks: checks}
}

type Report struct {
	Status string
	Down   []ProbeReport
}

type ProbeReport struct {
	Name   string `json:"-"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Cause  error  `json:"-"`
}

func (r Report) MarshalJSON() ([]byte, error) {
	out := map[string]any{"status": r.Status}
	for _, d := range r.Down {
		out[d.Name] = d
	}
	return json.Marshal(out)
}

func (s *Service) Names() []string {
	var names []string
	for _, c := range s.checks {
		if !c.Required {
			names = append(names, c.Name)
		}
	}
	return names
}

func (s *Service) Check(ctx context.Context) (Report, error) {
	report := Report{Status: "ok"}
	for _, c := range s.checks {
		err := c.Probe.Ready(ctx)
		if err == nil {
			continue
		}
		if c.Required {
			return Report{}, apperror.Wrap(apperror.Unavailable, c.Name+" unavailable", err)
		}
		detail := err.Error()
		var app *apperror.Error
		if errors.As(err, &app) {
			detail = app.Message
		}
		report.Down = append(report.Down, ProbeReport{Name: c.Name, Status: "unavailable", Detail: detail, Cause: err})
	}
	return report, nil
}
