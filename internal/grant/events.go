package grant

import (
	"context"
	"strconv"

	"gorm.io/gorm"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/model"
)

const (
	resourceWork      = "work"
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
	r := &rights{by: creator}
	r.add(creator, resourceWork, id, "manage")
	r.add(creator, resourceWork, id+".*", "create", "manage")
	r.add(approver, resourceWork, id, "approve")
	r.add(approver, resourceWork, id+".*", "approve")
	return s.write(ctx, r)
}

// SetWorker makes assignee, and no one else, the holder of the right to work on item id. An empty
// assignee clears it. Rows written by hand (delegations) are left alone.
func (s *Store) SetWorker(ctx context.Context, id, assignee string) error {
	ctx, cancel := s.db.Context(ctx)
	defer cancel()
	return s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		drop := tx.Where("resource = ? AND scope = ? AND action = ? AND source = ?", resourceWork, id, "work", model.GrantEvent)
		if grantable(assignee) {
			drop = drop.Where("principal <> ?", assignee)
		}
		if err := drop.Delete(&model.Grant{}).Error; err != nil {
			return err
		}
		r := &rights{}
		r.add(assignee, resourceWork, id, "work")
		for _, g := range r.rows {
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
