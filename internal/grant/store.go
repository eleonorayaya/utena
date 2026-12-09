// Package grant keeps the grants table: who may do what, and the one-time step that gives today's
// things to a person.
package grant

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
)

type Store struct {
	db *database.DB
}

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
