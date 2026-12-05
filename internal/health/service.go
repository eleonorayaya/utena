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

func (s *Service) Check(ctx context.Context) error {
	if err := s.db.Ping(ctx); err != nil {
		return apperror.Wrap(apperror.Unavailable, "database unavailable", err)
	}
	if s.work == nil {
		return nil
	}
	if err := s.work.Ready(ctx); err != nil {
		var app *apperror.Error
		if errors.As(err, &app) {
			return err
		}
		return apperror.Wrap(apperror.Unavailable, err.Error(), err)
	}
	return nil
}
