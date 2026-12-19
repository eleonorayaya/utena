package grant

import (
	"context"
	"strconv"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/model"
)

const (
	resourceProjects  = "projects"
	resourceArtifacts = "artifacts"
)

// rights collects event grants for one request.
type rights struct {
	by   string
	rows []model.Grant
}

func (r *rights) add(principal, resource, scope string, actions ...string) {
	if !grantable(principal) {
		return
	}
	for _, action := range actions {
		g := model.Grant{Principal: principal, Resource: resource, Scope: scope, Action: action, Source: model.GrantEvent}
		if grantable(r.by) {
			by := r.by
			g.GrantedBy = &by
		}
		r.rows = append(r.rows, g)
	}
}

// grantable says whether a caller or holder can be named in a grant: the stored owner, no one and the
// approver "none" cannot.
func grantable(principal string) bool {
	return principal != "" && principal != StoredOwner && principal != api.ApproverNone
}

func (s *Store) write(ctx context.Context, r *rights) error {
	if len(r.rows) == 0 {
		return nil
	}
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, g := range r.rows {
			if _, err := addRoot(tx, g); err != nil {
				return err
			}
		}
		return nil
	})
}

// ProjectCreated gives the creator of project the rights over it that the hand-over gives for today's projects.
func (s *Store) ProjectCreated(ctx context.Context, creator, project string) error {
	r := &rights{by: creator}
	r.add(creator, resourceProjects, project, "manage", "delete")
	r.add(creator, resourceWork, project, "manage")
	r.add(creator, resourceWork, project+".*", "create", "manage", "work", "approve")
	return s.write(ctx, r)
}

// WorkCreated gives the creator of item id its management and the approver, named or by default the
// creator, the right to approve it and what is under it. approver is a principal or "none".
func (s *Store) WorkCreated(ctx context.Context, creator, id, approver string) error {
	return s.write(ctx, workCreatedRights(creator, id, approver))
}

func workCreatedRights(creator, id, approver string) *rights {
	r := &rights{by: creator}
	r.add(creator, resourceWork, id, "manage")
	r.add(creator, resourceWork, id+".*", "create", "manage")
	r.add(approver, resourceWork, id, "approve")
	r.add(approver, resourceWork, id+".*", "approve")
	return r
}

// Worker is an item and who is now assigned it. Goal says the item is a goal, whose assignee is its
// lead; Creator is who created it, whose create under it stays when the lead changes.
type Worker struct {
	ID, Assignee, Creator string
	Goal                  bool
}

// workerRows are the rows w's assignee holds while assigned: work on the item and, on a goal, create and
// work under it. Rows are source=event with no granted_by.
func workerRows(w Worker) []model.Grant {
	r := &rights{}
	r.add(w.Assignee, resourceWork, w.ID, "work")
	if w.Goal {
		r.add(w.Assignee, resourceWork, w.ID+".*", "create", "work")
	}
	return r.rows
}

// SetWorker makes w's assignee, and no one else, the holder of the rows assignment gives (workerRows). An
// empty assignee clears them. The creator's create under a goal and rows written by hand (delegations) are
// left alone.
func (s *Store) SetWorker(ctx context.Context, w Worker) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		drop := func(scope, action string, keep ...string) error {
			q := tx.Where("resource = ? AND scope = ? AND action = ? AND source = ?", resourceWork, scope, action, model.GrantEvent)
			for _, k := range keep {
				if grantable(k) {
					q = q.Where("principal <> ?", k)
				}
			}
			return q.Delete(&model.Grant{}).Error
		}
		if err := drop(w.ID, "work", w.Assignee); err != nil {
			return err
		}
		if w.Goal {
			if err := drop(w.ID+".*", "work", w.Assignee); err != nil {
				return err
			}
			if err := drop(w.ID+".*", "create", w.Assignee, w.Creator); err != nil {
				return err
			}
		}
		for _, g := range workerRows(w) {
			if _, err := addRoot(tx, g); err != nil {
				return err
			}
		}
		return nil
	})
}

// ArtifactAttached lets the attacher delete the version it wrote.
func (s *Store) ArtifactAttached(ctx context.Context, by, item, name string, version int) error {
	r := &rights{by: by}
	r.add(by, resourceArtifacts, item+"/"+name+"@"+strconv.Itoa(version), "delete")
	return s.write(ctx, r)
}
