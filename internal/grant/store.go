// Package grant keeps the grants table: who may do what, and the one-time step that gives today's
// things to a person.
package grant

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
)

type Grants interface {
	AddRoot(ctx context.Context, g model.Grant) (bool, error)
	WorkCreated(ctx context.Context, creator, id, approver string) error
	SetWorker(ctx context.Context, w Worker) error
	HandedOver(ctx context.Context) (string, error)
	Projects(ctx context.Context) ([]string, error)
	Holds(ctx context.Context, principal, resource, action string, t Target) (bool, error)
	StarScopes(ctx context.Context, principal, resource, action string) ([]string, error)
}

type Store struct {
	db *database.DB
}

var _ Grants = (*Store)(nil)

func NewStore(db *database.DB) *Store { return &Store{db: db} }

// AddRoot writes a grant that has no parent, and says whether it was new: a grant with the same
// principal, resource, scope and action is left alone.
func (s *Store) AddRoot(ctx context.Context, g model.Grant) (bool, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return addRoot(s.db.Gorm().WithContext(ctx), g)
}

func addRoot(tx *gorm.DB, g model.Grant) (bool, error) {
	g.Parent = nil
	if g.CreatedAt.IsZero() {
		g.CreatedAt = time.Now().UTC()
	}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&g)
	return res.RowsAffected > 0, res.Error
}

// Principals lists the distinct principals that hold a grant of the given source, in name order.
func (s *Store) Principals(ctx context.Context, source string) ([]string, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return principals(s.db.Gorm().WithContext(ctx), source)
}

func principals(tx *gorm.DB, source string) ([]string, error) {
	var out []string
	err := tx.Model(&model.Grant{}).Where("source = ?", source).Distinct().Order("principal").Pluck("principal", &out).Error
	return out, err
}

// HandedOver is the person the one-time hand-over gave today's things to, or "" before it ran.
func (s *Store) HandedOver(ctx context.Context) (string, error) {
	list, err := s.Principals(ctx, model.GrantPerson)
	if err != nil || len(list) == 0 {
		return "", err
	}
	return list[0], nil
}

func (s *Store) Holds(ctx context.Context, principal, resource, action string, t Target) (bool, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var n int64
	err := s.db.Gorm().WithContext(ctx).Model(&model.Grant{}).
		Where("principal = ? AND resource = ? AND action = ? AND scope IN ?", principal, resource, action, t.scopes()).
		Count(&n).Error
	return n > 0, err
}

// StarScopes are the "X.*" scopes who holds for the resource and action.
func (s *Store) StarScopes(ctx context.Context, principal, resource, action string) ([]string, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []string
	err := s.db.Gorm().WithContext(ctx).Model(&model.Grant{}).
		Where("principal = ? AND resource = ? AND action = ? AND scope LIKE ?", principal, resource, action, "%"+starSuffix).
		Pluck("scope", &out).Error
	return out, err
}

func (s *Store) Covering(ctx context.Context, principal, resource, action string, t Target) ([]model.Grant, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var rows []model.Grant
	err := s.db.Gorm().WithContext(ctx).
		Where("principal = ? AND resource = ? AND action = ?", principal, resource, action).
		Order("created_at, id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(g model.Grant) bool { return !t.Covered(g.Scope) }), nil
}

func (s *Store) Delegate(ctx context.Context, parent model.Grant, principal, scope, by string, now time.Time) (model.Grant, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	g := model.Grant{
		Principal: principal, Resource: parent.Resource, Scope: scope, Action: parent.Action,
		GrantedBy: &by, Parent: &parent.ID, Source: model.GrantDelegation, CreatedAt: now.UTC(),
	}
	return g, s.db.Gorm().WithContext(ctx).Create(&g).Error
}

func (s *Store) Find(ctx context.Context, id string) (model.Grant, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var g model.Grant
	err := s.db.Gorm().WithContext(ctx).Where("id = ?", id).Limit(1).Find(&g).Error
	if err == nil && g.ID == "" {
		err = ErrNotFound
	}
	return g, err
}

func (s *Store) Delete(ctx context.Context, id string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	res := s.db.Gorm().WithContext(ctx).Where("id = ?", id).Delete(&model.Grant{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

func (s *Store) List(ctx context.Context, to, by string) ([]model.Grant, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	q := s.db.Gorm().WithContext(ctx).Order("created_at, id")
	if to != "" {
		q = q.Where("principal = ?", to)
	}
	if by != "" {
		q = q.Where("granted_by = ?", by)
	}
	var rows []model.Grant
	return rows, q.Find(&rows).Error
}

var ErrNotFound = errors.New("no such grant")

func Format(g model.Grant) string { return strings.Join([]string{g.Resource, g.Scope, g.Action}, ":") }
