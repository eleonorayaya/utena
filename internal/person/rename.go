package person

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/work"
)

var (
	// ErrUnknownName is a rename to a name no one has signed in with.
	ErrUnknownName = errors.New("is not a person this server knows")
	// ErrNowhere is a rename of a login that nothing is stored under.
	ErrNowhere = errors.New("is stored nowhere")
)

// Work is what a rename reads and writes in the work store.
type Work interface {
	OpenAll(ctx context.Context) ([]work.Item, error)
	SetAssignee(ctx context.Context, id, assignee string) error
	ReplaceLabel(ctx context.Context, id, from, to string) error
}

// Renamed is what a rename changed, or with a dry run would change.
type Renamed struct {
	// Items are the ids of the open items whose holder or approver changes.
	Items     []string
	Artifacts int64
}

// RenameLogin makes everything stored under person:UUID (open items' holder and approver label,
// artifact authors) belong to person:NAME, and records UUID as NAME's login so that it reads as NAME
// from then on. NAME must be a person the server knows. Running it again finds nothing more to change.
func (s *Service) RenameLogin(ctx context.Context, uuid, name string, w Work, dry bool) (Renamed, error) {
	known, err := s.store.Has(ctx, name)
	if err != nil {
		return Renamed{}, err
	}
	if !known {
		return Renamed{}, fmt.Errorf("%s %w: they sign in once first", name, ErrUnknownName)
	}
	from, to := "person:"+uuid, "person:"+name
	open, err := w.OpenAll(ctx)
	if err != nil {
		return Renamed{}, err
	}
	var ids []string
	for _, it := range open {
		if it.Holder() == from || slices.Contains(it.Labels, api.ApproverLabelPrefix+from) {
			ids = append(ids, it.ID)
		}
	}
	artifacts, err := s.store.CountStored(ctx, from)
	if err != nil {
		return Renamed{}, err
	}
	current, err := s.store.NameOf(ctx, uuid)
	if err != nil {
		return Renamed{}, err
	}
	res := Renamed{Items: ids, Artifacts: artifacts}
	if len(ids) == 0 && artifacts == 0 && current == "" {
		return res, fmt.Errorf("%s %w", from, ErrNowhere)
	}
	if dry {
		return res, nil
	}
	for _, it := range open {
		if !slices.Contains(ids, it.ID) {
			continue
		}
		if it.Holder() == from {
			if err := w.SetAssignee(ctx, it.ID, to); err != nil {
				return res, err
			}
		}
		if label := api.ApproverLabelPrefix + from; slices.Contains(it.Labels, label) {
			if err := w.ReplaceLabel(ctx, it.ID, label, api.ApproverLabelPrefix+to); err != nil {
				return res, err
			}
		}
	}
	return res, s.store.Restore(ctx, from, to, name, uuid, s.now())
}
