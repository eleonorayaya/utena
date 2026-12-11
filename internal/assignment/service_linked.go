package assignment

import (
	"context"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/work"
)

// Brief is work brief: the item with the items it follows.
func (s *Service) Brief(ctx context.Context, c Caller, id string) (api.WorkBriefResponse, error) {
	it, err := s.work.Show(ctx, c.Actor, id)
	if err != nil {
		return api.WorkBriefResponse{}, work.AppError(err)
	}
	shown := it.API()
	linked, more, err := s.Linked(ctx, c, shown)
	if err != nil {
		return api.WorkBriefResponse{}, err
	}
	return api.WorkBriefResponse{Item: shown, Linked: linked, LinkedMore: more}, nil
}

// Linked follows the links of shown, one level: its ancestors (the goal first) and its after items, each once,
// a gate not at all. At most api.MaxLinked are returned in full; the ids of the rest are the second result.
// An item that cannot be read comes back as its bare id.
func (s *Service) Linked(ctx context.Context, c Caller, shown api.WorkItem) ([]api.LinkedItem, []string, error) {
	seen := map[string]bool{shown.ID: true}
	type ref struct {
		relation string
		item     work.Item
		ok       bool
		id       string
	}
	read := func(id string) (ref, error) {
		it, err := s.work.Show(ctx, c.Actor, id)
		if err != nil {
			if ctx.Err() != nil {
				return ref{}, ctx.Err()
			}
			return ref{id: id}, nil
		}
		return ref{item: it, ok: true, id: id}, nil
	}
	var ancestors []ref
	for next := shown.Parent; next != "" && !seen[next]; {
		seen[next] = true
		r, err := read(next)
		if err != nil {
			return nil, nil, apperror.Wrap(apperror.Internal, err.Error(), err)
		}
		ancestors = append(ancestors, r)
		next = ""
		if r.ok {
			next = r.item.Parent
		}
	}
	var refs []ref
	for i := len(ancestors) - 1; i >= 0; i-- {
		r := ancestors[i]
		r.relation = api.LinkParent
		if r.ok && work.TypeName(r.item) == "goal" {
			r.relation = api.LinkGoal
		}
		refs = append(refs, r)
	}
	for _, id := range shown.After {
		if seen[id] {
			continue
		}
		seen[id] = true
		r, err := read(id)
		if err != nil {
			return nil, nil, apperror.Wrap(apperror.Internal, err.Error(), err)
		}
		if r.ok && work.TypeName(r.item) == "gate" {
			continue
		}
		r.relation = api.LinkAfter
		refs = append(refs, r)
	}
	out := make([]api.LinkedItem, 0, min(len(refs), api.MaxLinked))
	var more []string
	for i, r := range refs {
		if i >= api.MaxLinked {
			more = append(more, r.id)
			continue
		}
		li := api.LinkedItem{Relation: r.relation, Item: api.WorkItem{ID: r.id}, Artifacts: []api.Artifact{}}
		if !r.ok {
			li.Unreadable = true
			out = append(out, li)
			continue
		}
		li.Item = r.item.API()
		if s.artifacts != nil {
			list, err := s.artifacts.List(ctx, r.id)
			if err != nil {
				if ctx.Err() != nil {
					return nil, nil, apperror.Wrap(apperror.Internal, err.Error(), err)
				}
				s.logger.WarnContext(ctx, "artifacts of a linked item not listed", "item", r.id, "error", err)
			} else if list != nil {
				li.Artifacts = list
			}
		}
		out = append(out, li)
	}
	return out, more, nil
}
