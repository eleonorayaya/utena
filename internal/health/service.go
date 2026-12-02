package health

import (
	"context"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
)

type Service struct {
	db *database.DB
}

func NewService(db *database.DB) *Service { return &Service{db: db} }

func (s *Service) Check(ctx context.Context) error {
	if err := s.db.Ping(ctx); err != nil {
		return apperror.Wrap(apperror.Unavailable, "database unavailable", err)
	}
	return nil
}
