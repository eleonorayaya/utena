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

// Carrier says, for a new version of a name, where the lines of the version before it went.
type Carrier func(ctx context.Context, prev, next model.ArtifactVersion) (Remap, error)

// AddOptions is what a new version does to the comments of its name, in the same transaction: Resolve are the
// numbers of threads it resolves (by Actor), and Carry moves every sent thread to it.
type AddOptions struct {
	Resolve []int
	Actor   string
	Carry   Carrier
}

func (s *Store) Add(ctx context.Context, item, name string, v model.ArtifactVersion, o AddOptions) (Row, error) {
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
		if err := tx.Create(&v).Error; err != nil {
			return err
		}
		return s.commentsFollow(ctx, tx, item, name, v, o)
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

// DeleteVersion removes a version. When it was the newest, the threads that sat on it, or were resolved in it, go
// back to the newest version left, detached, and the ones resolved in it are open again.
func (s *Store) DeleteVersion(ctx context.Context, id string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var v model.ArtifactVersion
		if err := tx.Where("id = ?", id).Take(&v).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		var newest int
		if err := tx.Raw("SELECT MAX(version) FROM artifact_versions WHERE artifact_id = ?", v.ArtifactID).Scan(&newest).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ?", id).Delete(&model.ArtifactVersion{}).Error; err != nil {
			return err
		}
		if newest != v.Version {
			return nil
		}
		var left int
		if err := tx.Raw("SELECT COALESCE(MAX(version), 0) FROM artifact_versions WHERE artifact_id = ?", v.ArtifactID).Scan(&left).Error; err != nil || left == 0 {
			return err
		}
		own := "parent_id IS NULL AND artifact_version_id IN (SELECT id FROM artifact_versions WHERE artifact_id = ?)"
		if err := tx.Exec("UPDATE comments SET resolved_by = NULL, resolved_in = NULL, resolved_at = NULL WHERE "+own+" AND resolved_in = ?", v.ArtifactID, v.Version).Error; err != nil {
			return err
		}
		return tx.Exec("UPDATE comments SET cur_version = ?, cur_from = NULL, cur_to = NULL WHERE "+own+" AND cur_version = ?", left, v.ArtifactID, v.Version).Error
	})
}
