package project

import (
	"context"
	"fmt"
)

// NextGoalID takes the next number of the project's prefix and returns the id PREFIX-N of its next
// goal. Numbers are never given out twice, so a create that fails afterwards leaves a gap.
func (s *Service) NextGoalID(ctx context.Context, name string) (string, error) {
	prefix, n, err := s.store.NextSeq(ctx, name)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%d", prefix, n), nil
}
