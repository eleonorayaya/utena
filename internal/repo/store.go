package repo

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/record"
)

var (
	ErrNotFound = apperror.New(apperror.NotFound, "repo not found")
	ErrExists   = apperror.New(apperror.Conflict, "repo exists")
	ErrInUse    = errors.New("repo is in use")
)

type Store struct {
	db *database.DB
}

func NewStore(db *database.DB) *Store { return &Store{db: db} }

func (s *Store) Create(ctx context.Context, r *record.Repo) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Create(r).Error
	if database.IsDuplicate(err) {
		return ErrExists
	}
	if err != nil {
		return fmt.Errorf("create repo: %w", err)
	}
	return nil
}

func (s *Store) Get(ctx context.Context, name string) (*record.Repo, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var r record.Repo
	err := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get repo: %w", err)
	}
	return &r, nil
}

func (s *Store) List(ctx context.Context) ([]record.Repo, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var repos []record.Repo
	if err := s.db.Gorm().WithContext(ctx).Find(&repos).Error; err != nil {
		return nil, fmt.Errorf("list repos: %w", err)
	}
	return repos, nil
}

func (s *Store) Delete(ctx context.Context, name string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("name = ?", name).Delete(&record.Repo{})
	if database.IsRestrictViolation(res.Error) {
		return ErrInUse
	}
	if res.Error != nil {
		return fmt.Errorf("delete repo: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
