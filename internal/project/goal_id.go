package project

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
)

// WithPrefixRegistrar sets how the service tells the work database which prefixes may start an
// id: register gets the full list (the prefix of every project and the database's own) and must
// make it the allowed set. Without it no prefix is registered.
func (s *Service) WithPrefixRegistrar(register func(ctx context.Context, prefixes []string) error) *Service {
	s.register = register
	return s
}

// NextGoalID takes the next number of the project's prefix and returns the id PREFIX-N of its next
// goal. Numbers are never given out twice, so a create that fails afterwards leaves a gap.
func (s *Service) NextGoalID(ctx context.Context, name string) (string, error) {
	prefix, n, err := s.store.NextSeq(ctx, name)
	if errors.Is(err, ErrNotFound) {
		if p, perr := s.store.ByName(ctx, name); perr == nil && p.Prefix == "" {
			return "", apperror.New(apperror.Invalid, fmt.Sprintf("project %s has no goal-id prefix, because its name is not a valid prefix (a prefix cannot be added later)", name))
		}
		return "", err
	}
	if err != nil {
		return "", err
	}
	if err := s.syncPrefix(ctx, prefix); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%d", prefix, n), nil
}

// syncPrefix makes the work database accept the prefix, once per prefix while the server runs.
func (s *Service) syncPrefix(ctx context.Context, prefix string) error {
	if s.register == nil {
		return nil
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if s.synced[prefix] {
		return nil
	}
	all, err := s.store.Prefixes(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(all, api.UtenaProjectPrefix) {
		all = append(all, api.UtenaProjectPrefix)
	}
	slices.Sort(all)
	if err := s.register(ctx, all); err != nil {
		reason := err.Error()
		var app *apperror.Error
		if errors.As(err, &app) {
			reason = app.Message
		}
		return apperror.Wrap(apperror.Unavailable, "cannot register the prefix with the work database: "+reason, err)
	}
	if s.synced == nil {
		s.synced = map[string]bool{}
	}
	for _, p := range all {
		s.synced[p] = true
	}
	return nil
}
