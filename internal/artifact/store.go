package artifact

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
)

var ErrNotFound = apperror.New(apperror.NotFound, "no such artifact")

type Store struct {
	db *database.DB
}

func NewStore(db *database.DB) *Store { return &Store{db: db} }

type Row struct {
	Item string
	Name string
	model.ArtifactVersion
}

func (s *Store) Add(ctx context.Context, item, name string, v model.ArtifactVersion) (Row, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var parent struct {
			ID          string
			LastVersion int
		}
		err := tx.Raw(`INSERT INTO artifacts (id, item, name, last_version, created_at, updated_at) VALUES (?, ?, ?, 1, ?, ?)
			ON CONFLICT (item, name) DO UPDATE SET last_version = artifacts.last_version + 1, updated_at = excluded.updated_at
			RETURNING id, last_version`, model.NewID(), item, name, now, now).Scan(&parent).Error
		if err != nil {
			return err
		}
		v.ArtifactID, v.Version = parent.ID, parent.LastVersion
		return tx.Create(&v).Error
	})
	if err != nil {
		return Row{}, err
	}
	return Row{Item: item, Name: name, ArtifactVersion: v}, nil
}

func (s *Store) rows(ctx context.Context, where string, args ...any) ([]Row, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var rows []Row
	err := s.db.Gorm().WithContext(ctx).Table("artifact_versions").
		Select("artifacts.item, artifacts.name, artifact_versions.*").
		Joins("JOIN artifacts ON artifacts.id = artifact_versions.artifact_id").
		Where(where, args...).
		Order("artifacts.name, artifact_versions.version").
		Scan(&rows).Error
	return rows, err
}

// Latest is the newest version of one name, with how many versions the name has.
type Latest struct {
	Row
	Versions int
}

// Latest returns the newest version of each name of item, by name.
func (s *Store) Latest(ctx context.Context, item string) ([]Latest, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var out []Latest
	err := s.db.Gorm().WithContext(ctx).Table("artifact_versions").
		Select(`artifacts.item, artifacts.name, artifact_versions.*,
			(SELECT COUNT(*) FROM artifact_versions AS c WHERE c.artifact_id = artifacts.id) AS versions`).
		Joins("JOIN artifacts ON artifacts.id = artifact_versions.artifact_id").
		Where(`artifacts.item = ? AND artifact_versions.version =
			(SELECT MAX(m.version) FROM artifact_versions AS m WHERE m.artifact_id = artifacts.id)`, item).
		Order("artifacts.name").
		Scan(&out).Error
	return out, err
}

func (s *Store) Versions(ctx context.Context, item, name string) ([]Row, error) {
	rows, err := s.rows(ctx, "artifacts.item = ? AND artifacts.name = ?", item, name)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return rows, nil
}

func (s *Store) DeleteVersion(ctx context.Context, id string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := s.db.Gorm().WithContext(ctx).Where("id = ?", id).Delete(&model.ArtifactVersion{}).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}
