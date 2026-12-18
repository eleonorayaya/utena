package project

import (
	"context"
	"errors"
	"fmt"

	"github.com/eleonorayaya/utena/internal/apperror"
)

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
	return fmt.Sprintf("%s-%d", prefix, n), nil
}
