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
	db        *database.DB
	work      Probe
	artifacts Probe
}

func NewService(db *database.DB, work, artifacts Probe) *Service {
	return &Service{db: db, work: work, artifacts: artifacts}
}

type Report struct {
	Status    string      `json:"status"`
	Work      *WorkReport `json:"work,omitempty"`
	Artifacts *WorkReport `json:"artifacts,omitempty"`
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
	report.Work = probe(ctx, s.work)
	report.Artifacts = probe(ctx, s.artifacts)
	return report, nil
}

func probe(ctx context.Context, p Probe) *WorkReport {
	if p == nil {
		return nil
	}
	err := p.Ready(ctx)
	if err == nil {
		return nil
	}
	detail := err.Error()
	var app *apperror.Error
	if errors.As(err, &app) {
		detail = app.Message
	}
	return &WorkReport{Status: "unavailable", Detail: detail, Cause: err}
}
