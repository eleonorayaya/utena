package health

import (
	"context"
	"errors"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
)

type Probe interface {
	Ready(ctx context.Context) error
}

type Service struct {
	db   *database.DB
	work Probe
}

func NewService(db *database.DB, work Probe) *Service { return &Service{db: db, work: work} }

type Report struct {
	Status string      `json:"status"`
	Work   *WorkReport `json:"work,omitempty"`
}

type WorkReport struct {
	Status string `json:"status"`
	Detail string `json:"detail"`
	Cause  error  `json:"-"`
}

func (s *Service) Check(ctx context.Context) (Report, error) {
	if err := s.db.Ping(ctx); err != nil {
		return Report{}, apperror.Wrap(apperror.Unavailable, "database unavailable", err)
	}
	report := Report{Status: "ok"}
	if s.work == nil {
		return report, nil
	}
	if err := s.work.Ready(ctx); err != nil {
		detail := err.Error()
		var app *apperror.Error
		if errors.As(err, &app) {
			detail = app.Message
		}
		report.Work = &WorkReport{Status: "unavailable", Detail: detail, Cause: err}
	}
	return report, nil
}
