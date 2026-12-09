// Package person keeps the people table: the names the server has seen sign in.
package person

import (
	"context"
	"errors"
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

// Touch records that name was seen at now. A subject, when given, replaces the stored one.
func (s *Store) Touch(ctx context.Context, name, subject string, now time.Time) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	set := map[string]any{"last_seen": now}
	if subject != "" {
		set["subject"] = subject
	}
	return s.db.Gorm().WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.Assignments(set),
	}).Create(&model.Person{Name: name, Subject: subject, FirstSeen: now, LastSeen: now}).Error
}

// Has says whether a person of this name has been seen.
func (s *Store) Has(ctx context.Context, name string) (bool, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var n int64
	err := s.db.Gorm().WithContext(ctx).Model(&model.Person{}).Where("name = ?", name).Count(&n).Error
	return n > 0, err
}

// NameOf is the name of the newest person (by last_seen) with this login subject, or "" when none is known.
func (s *Store) NameOf(ctx context.Context, subject string) (string, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var p model.Person
	err := s.db.Gorm().WithContext(ctx).Where("subject = ?", subject).Order("last_seen DESC").Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return p.Name, err
}

// CountStored is how many artifact versions were made by this stored actor.
func (s *Store) CountStored(ctx context.Context, stored string) (int64, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var n int64
	err := s.db.Gorm().WithContext(ctx).Model(&model.ArtifactVersion{}).Where("created_by = ?", stored).Count(&n).Error
	return n, err
}

// Restore rewrites the author of the artifact versions made by from to to, and makes subject the
// login of the person called name (the newest holder of it).
func (s *Store) Restore(ctx context.Context, from, to, name, subject string, now time.Time) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.ArtifactVersion{}).Where("created_by = ?", from).Update("created_by", to).Error; err != nil {
			return err
		}
		return tx.Model(&model.Person{}).Where("name = ?", name).Updates(map[string]any{"subject": subject, "last_seen": now}).Error
	})
}
