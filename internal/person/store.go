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

// ErrNameTaken is a rename onto a name that another subject holds.
var ErrNameTaken = errors.New("that name belongs to another login")

// Rename gives the person with this subject the name, or adds that person.
func (s *Store) Rename(ctx context.Context, subject, name string, now time.Time, dry bool) (string, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	result := ""
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var byName model.Person
		nameErr := tx.Where("name = ?", name).Take(&byName).Error
		if nameErr != nil && !errors.Is(nameErr, gorm.ErrRecordNotFound) {
			return nameErr
		}
		var bySubject model.Person
		subjErr := tx.Where("subject = ?", subject).Take(&bySubject).Error
		if subjErr != nil && !errors.Is(subjErr, gorm.ErrRecordNotFound) {
			return subjErr
		}
		hasName, hasSubject := nameErr == nil, subjErr == nil
		switch {
		case hasName && hasSubject && byName.ID == bySubject.ID:
			result = "same"
		case hasName && byName.Subject == "":
			// A person seen in token mode, now known by their login too.
			result = "renamed"
			if hasSubject {
				return ErrNameTaken
			}
			if !dry {
				return tx.Model(&byName).Update("subject", subject).Error
			}
		case hasName:
			return ErrNameTaken
		case hasSubject:
			result = "renamed"
			if !dry {
				return tx.Model(&bySubject).Update("name", name).Error
			}
		default:
			result = "added"
			if !dry {
				return tx.Create(&model.Person{Name: name, Subject: subject, FirstSeen: now, LastSeen: now}).Error
			}
		}
		return nil
	})
	return result, err
}

// Has says whether a person of this name has been seen.
func (s *Store) Has(ctx context.Context, name string) (bool, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var n int64
	err := s.db.Gorm().WithContext(ctx).Model(&model.Person{}).Where("name = ?", name).Count(&n).Error
	return n > 0, err
}

// NameOf is the name of the person with this login subject, or "" when none is known.
func (s *Store) NameOf(ctx context.Context, subject string) (string, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var p model.Person
	err := s.db.Gorm().WithContext(ctx).Where("subject = ?", subject).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return p.Name, err
}
