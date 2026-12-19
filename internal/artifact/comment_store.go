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

var (
	ErrNoComment   = apperror.New(apperror.NotFound, "no such comment")
	errNoDrafts    = apperror.New(apperror.Conflict, "nothing to send")
	errNotOpen     = apperror.New(apperror.Invalid, "a comment to resolve is not an open comment of the artifact")
	numberAttempts = 8
)

// Thread is a thread's first comment with the artifact it is on and the version it was written on.
type Thread struct {
	model.Comment
	Name    string
	Version int
}

const openOfName = "parent_id IS NULL AND sent_at IS NOT NULL AND resolved_at IS NULL AND artifact_version_id IN (SELECT v.id FROM artifact_versions v JOIN artifacts a ON a.id = v.artifact_id WHERE a.item = ? AND a.name = ?)"

// commentsFollow resolves the threads a new version names and moves every sent thread of the name to it.
func (s *Store) commentsFollow(ctx context.Context, tx *gorm.DB, item, name string, v model.ArtifactVersion, o AddOptions) error {
	now := time.Now().UTC()
	for _, n := range o.Resolve {
		res := tx.Model(&model.Comment{}).Where("item = ? AND number = ? AND "+openOfName, item, n, item, name).
			Updates(map[string]any{"resolved_by": o.Actor, "resolved_in": v.Version, "resolved_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errNotOpen
		}
	}
	var prev model.ArtifactVersion
	err := tx.Where("artifact_id = ? AND version < ?", v.ArtifactID, v.Version).Order("version DESC").Limit(1).Take(&prev).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var threads []model.Comment
	if err := tx.Where("parent_id IS NULL AND sent_at IS NOT NULL AND cur_version = ? AND artifact_version_id IN (SELECT id FROM artifact_versions WHERE artifact_id = ?)", prev.Version, v.ArtifactID).Find(&threads).Error; err != nil || len(threads) == 0 {
		return err
	}
	remap := Remap(detached)
	if o.Carry != nil {
		if remap, err = o.Carry(ctx, prev, v); err != nil {
			return err
		}
	}
	for _, t := range threads {
		set := map[string]any{"cur_version": v.Version, "cur_from": nil, "cur_to": nil}
		if t.CurFrom != nil && t.CurTo != nil {
			if from, to, ok := remap(*t.CurFrom, *t.CurTo); ok {
				set["cur_from"], set["cur_to"] = from, to
			}
		}
		if err := tx.Model(&model.Comment{}).Where("id = ?", t.ID).Updates(set).Error; err != nil {
			return err
		}
	}
	return nil
}

// OpenNumbers reports which of the numbers are not open sent threads of the name.
func (s *Store) NotOpen(ctx context.Context, item, name string, numbers []int) ([]int, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var open []int
	err := s.db.Gorm().WithContext(ctx).Model(&model.Comment{}).Where("item = ? AND "+openOfName, item, item, name).Pluck("number", &open).Error
	if err != nil {
		return nil, err
	}
	have := map[int]bool{}
	for _, n := range open {
		have[n] = true
	}
	var missing []int
	for _, n := range numbers {
		if !have[n] {
			missing = append(missing, n)
		}
	}
	return missing, nil
}

// numbered creates a row that takes the next number of its item, trying again when a concurrent one took it.
func numbered(tx func(func(*gorm.DB) error) error, next func(*gorm.DB) (int, error), create func(*gorm.DB, int) error) error {
	var err error
	for range numberAttempts {
		err = tx(func(db *gorm.DB) error {
			n, err := next(db)
			if err != nil {
				return err
			}
			return create(db, n)
		})
		if !database.IsDuplicate(err) {
			return err
		}
	}
	return err
}

func (s *Store) inTx(ctx context.Context) func(func(*gorm.DB) error) error {
	return func(f func(*gorm.DB) error) error {
		return s.db.Gorm().WithContext(ctx).Transaction(f)
	}
}

func nextNumber(table, item string) func(*gorm.DB) (int, error) {
	return func(db *gorm.DB) (int, error) {
		var n int
		err := db.Raw("SELECT COALESCE(MAX(number), 0) + 1 FROM "+table+" WHERE item = ?", item).Scan(&n).Error
		return n, err
	}
}

// AddComment stores a first comment or a reply, giving it the next number of its item.
func (s *Store) AddComment(ctx context.Context, c model.Comment) (model.Comment, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	err := numbered(s.inTx(ctx), nextNumber("comments", c.Item), func(db *gorm.DB, n int) error {
		c.Number = n
		return db.Create(&c).Error
	})
	return c, err
}

// ByNumber is a comment of item, a reply or a thread's first.
func (s *Store) ByNumber(ctx context.Context, item string, n int) (model.Comment, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var c model.Comment
	err := s.db.Gorm().WithContext(ctx).Where("item = ? AND number = ?", item, n).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return c, ErrNoComment
	}
	return c, err
}

// ThreadOf is the first comment of the thread a comment belongs to.
func (s *Store) ThreadOf(ctx context.Context, c model.Comment) (model.Comment, error) {
	if c.ParentID == nil {
		return c, nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var t model.Comment
	err := s.db.Gorm().WithContext(ctx).Where("id = ?", *c.ParentID).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return t, ErrNoComment
	}
	return t, err
}

// Threads are the threads of item with the name and version they were written on, and the replies by thread id.
func (s *Store) Threads(ctx context.Context, item string) ([]Thread, map[string][]model.Comment, map[string]int, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var threads []Thread
	err := s.db.Gorm().WithContext(ctx).Table("comments").
		Select("comments.*, a.name AS name, v.version AS version").
		Joins("JOIN artifact_versions v ON v.id = comments.artifact_version_id").
		Joins("JOIN artifacts a ON a.id = v.artifact_id").
		Where("comments.item = ? AND comments.parent_id IS NULL", item).
		Order("comments.number").Scan(&threads).Error
	if err != nil {
		return nil, nil, nil, err
	}
	var replies []model.Comment
	if err := s.db.Gorm().WithContext(ctx).Where("item = ? AND parent_id IS NOT NULL", item).Order("number").Find(&replies).Error; err != nil {
		return nil, nil, nil, err
	}
	byThread := map[string][]model.Comment{}
	for _, r := range replies {
		byThread[*r.ParentID] = append(byThread[*r.ParentID], r)
	}
	var reviews []model.Review
	if err := s.db.Gorm().WithContext(ctx).Where("item = ?", item).Find(&reviews).Error; err != nil {
		return nil, nil, nil, err
	}
	numbers := map[string]int{}
	for _, r := range reviews {
		numbers[r.ID] = r.Number
	}
	return threads, byThread, numbers, nil
}

// SetBody replaces the body of a draft.
func (s *Store) SetBody(ctx context.Context, id, body string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return s.db.Gorm().WithContext(ctx).Model(&model.Comment{}).Where("id = ?", id).Updates(map[string]any{"body": body, "updated_at": time.Now().UTC()}).Error
}

func (s *Store) DeleteComment(ctx context.Context, id string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return s.db.Gorm().WithContext(ctx).Where("id = ?", id).Delete(&model.Comment{}).Error
}

// SetResolved marks a thread resolved in a version, or with in == 0 open again.
func (s *Store) SetResolved(ctx context.Context, id, by string, in int) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	set := map[string]any{"resolved_by": nil, "resolved_in": nil, "resolved_at": nil, "updated_at": time.Now().UTC()}
	if in > 0 {
		set["resolved_by"], set["resolved_in"], set["resolved_at"] = by, in, time.Now().UTC()
	}
	return s.db.Gorm().WithContext(ctx).Model(&model.Comment{}).Where("id = ?", id).Updates(set).Error
}

// Pending is the number the next review of item will have and how many drafts of the author's it would send.
func (s *Store) Pending(ctx context.Context, item, author string) (int, int, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	next, err := nextNumber("reviews", item)(s.db.Gorm().WithContext(ctx))
	if err != nil {
		return 0, 0, err
	}
	var drafts int64
	err = s.db.Gorm().WithContext(ctx).Model(&model.Comment{}).Where("item = ? AND author = ? AND parent_id IS NULL AND sent_at IS NULL", item, author).Count(&drafts).Error
	return next, int(drafts), err
}

// SendDrafts makes the author's drafts of item one review and returns it with the numbers it sent.
func (s *Store) SendDrafts(ctx context.Context, item, author, body string, sendBack bool) (model.Review, []int, error) {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	var review model.Review
	var sent []int
	err := numbered(s.inTx(ctx), nextNumber("reviews", item), func(db *gorm.DB, n int) error {
		var drafts []model.Comment
		if err := db.Where("item = ? AND author = ? AND parent_id IS NULL AND sent_at IS NULL", item, author).Order("number").Find(&drafts).Error; err != nil {
			return err
		}
		if len(drafts) == 0 && !sendBack {
			return errNoDrafts
		}
		review = model.Review{Item: item, Number: n, Author: author, Body: body, SendBack: sendBack}
		if err := db.Create(&review).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		sent = sent[:0]
		for _, d := range drafts {
			if err := db.Model(&model.Comment{}).Where("id = ?", d.ID).Updates(map[string]any{"review_id": review.ID, "sent_at": now, "updated_at": now}).Error; err != nil {
				return err
			}
			sent = append(sent, d.Number)
		}
		return nil
	})
	return review, sent, err
}
