package host

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
)

var (
	ErrNotFound      = apperror.New(apperror.NotFound, "no such host")
	ErrExists        = apperror.New(apperror.Conflict, "host already exists")
	ErrHasWorkspaces = apperror.New(apperror.Conflict, "host has workspaces or projects")
)

type Store struct {
	db *database.DB
}

var _ Hosts = (*Store)(nil)

func NewStore(db *database.DB) *Store { return &Store{db: db} }

func (s *Store) Create(ctx context.Context, h *model.Host) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Create(h).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrExists
	}
	return err
}

func (s *Store) Get(ctx context.Context, name string) (model.Host, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var h model.Host
	err := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Take(&h).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Host{}, ErrNotFound
	}
	return h, err
}

func (s *Store) ByIDs(ctx context.Context, ids []string) ([]model.Host, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var hosts []model.Host
	err := s.db.Gorm().WithContext(ctx).Where("id IN ?", ids).Find(&hosts).Error
	return hosts, err
}

func (s *Store) List(ctx context.Context) ([]model.Host, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var hosts []model.Host
	err := s.db.Gorm().WithContext(ctx).Find(&hosts).Error
	return hosts, err
}

func (s *Store) Delete(ctx context.Context, name string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Delete(&model.Host{})
	if database.IsRestrictViolation(res.Error) {
		return ErrHasWorkspaces
	}
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
