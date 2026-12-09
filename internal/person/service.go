package person

import (
	"context"
	"sync"
	"time"
)

// recordEvery is how often a name already seen is written again.
const recordEvery = time.Hour

type Service struct {
	store *Store
	now   func() time.Time

	mu   sync.Mutex
	seen map[string]time.Time
}

func NewService(store *Store, now func() time.Time) *Service {
	return &Service{store: store, now: now, seen: map[string]time.Time{}}
}

// Seen records that a person of this name signed in: at once the first time this process sees the
// name, then at most once an hour.
func (s *Service) Seen(ctx context.Context, name, subject string) error {
	now := s.now()
	s.mu.Lock()
	last, ok := s.seen[name]
	s.mu.Unlock()
	if ok && now.Sub(last) < recordEvery {
		return nil
	}
	if err := s.store.Touch(ctx, name, subject, now); err != nil {
		return err
	}
	s.mu.Lock()
	s.seen[name] = now
	s.mu.Unlock()
	return nil
}

// Known says whether a person of this name has signed in.
func (s *Service) Known(ctx context.Context, name string) (bool, error) {
	return s.store.Has(ctx, name)
}

// Rename says that the login subject belongs to name: it renames the person who holds the subject,
// or adds one. It is a no-op when that is already so, and refuses a name another subject holds.
// With dry set it writes nothing. The result says what was (or would be) done: "added", "renamed" or "same".
func (s *Service) Rename(ctx context.Context, subject, name string, dry bool) (string, error) {
	return s.store.Rename(ctx, subject, name, s.now(), dry)
}

// NameLookup is NameOf as a function of the subject alone, for a reader that has no context to pass.
// A failed lookup reads as no name.
func NameLookup(s *Service) func(subject string) string {
	return func(subject string) string {
		name, err := s.NameOf(context.Background(), subject)
		if err != nil {
			return ""
		}
		return name
	}
}

// NameOf is the name of the person with this login subject, or "".
func (s *Service) NameOf(ctx context.Context, subject string) (string, error) {
	return s.store.NameOf(ctx, subject)
}
