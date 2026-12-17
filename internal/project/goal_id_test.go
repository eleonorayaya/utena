package project_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/project"
)

func newGoalIDs(t *testing.T, projects map[string]string) (*project.Service, *[][]string) {
	t.Helper()
	store, _, add := seedHost(t)
	for name, prefix := range projects {
		add(name, prefix)
	}
	var mu sync.Mutex
	var calls [][]string
	svc := project.NewService(store, nil, nil, nil, nil).WithPrefixRegistrar(func(_ context.Context, prefixes []string) error {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, slices.Clone(prefixes))
		return nil
	})
	return svc, &calls
}

func TestService_NextGoalIDCountsPerPrefixAndRegistersThePrefixesOnce(t *testing.T) {
	t.Parallel()
	svc, calls := newGoalIDs(t, map[string]string{"alpha": "al", "beta": "beta"})
	ctx := context.Background()

	var got []string
	for _, name := range []string{"alpha", "alpha", "beta", "alpha"} {
		id, err := svc.NextGoalID(ctx, name)
		require.NoError(t, err)
		got = append(got, id)
	}

	assert.Equal(t, []string{"al-1", "al-2", "beta-1", "al-3"}, got)
	assert.Equal(t, [][]string{{"al", "beta", "ut"}}, *calls)
}

func TestService_NextGoalIDGivesNoNumberTwiceUnderConcurrentCalls(t *testing.T) {
	t.Parallel()
	svc, calls := newGoalIDs(t, map[string]string{"alpha": "al"})
	const n = 24
	ids := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := svc.NextGoalID(context.Background(), "alpha")
			assert.NoError(t, err)
			ids[i] = id
		}()
	}
	wg.Wait()

	seen := map[string]bool{}
	for _, id := range ids {
		assert.NotEmpty(t, id)
		assert.False(t, seen[id], id)
		seen[id] = true
	}
	assert.Len(t, seen, n)
	assert.Len(t, *calls, 1)
}

func TestService_NextGoalIDRefusesAProjectWithNoPrefix(t *testing.T) {
	t.Parallel()
	svc, calls := newGoalIDs(t, map[string]string{"9lives": ""})

	_, err := svc.NextGoalID(context.Background(), "9lives")

	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	assert.Equal(t, apperror.Invalid, app.Category)
	assert.Contains(t, app.Message, "project 9lives has no goal-id prefix")
	assert.Empty(t, *calls)
}

func TestService_NextGoalIDFailsWith503TextWhenTheRegistrationFailsAndRetriesNextTime(t *testing.T) {
	t.Parallel()
	store, _, add := seedHost(t)
	add("alpha", "al")
	failing := true
	svc := project.NewService(store, nil, nil, nil, nil).WithPrefixRegistrar(func(context.Context, []string) error {
		if failing {
			return errors.New("bd was not found")
		}
		return nil
	})

	_, err := svc.NextGoalID(context.Background(), "alpha")
	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	assert.Equal(t, apperror.Unavailable, app.Category)
	assert.Equal(t, "cannot register the prefix with the work database: bd was not found", app.Message)

	failing = false
	id, err := svc.NextGoalID(context.Background(), "alpha")
	require.NoError(t, err)
	assert.Equal(t, "al-2", id, "the failed call used number 1: a gap, never a reuse")
}

func TestService_NextGoalIDRegistersAPrefixAddedLater(t *testing.T) {
	t.Parallel()
	store, _, add := seedHost(t)
	add("alpha", "al")
	var calls [][]string
	svc := project.NewService(store, nil, nil, nil, nil).WithPrefixRegistrar(func(_ context.Context, prefixes []string) error {
		calls = append(calls, slices.Clone(prefixes))
		return nil
	})
	_, err := svc.NextGoalID(context.Background(), "alpha")
	require.NoError(t, err)
	add("beta", "beta")

	_, err = svc.NextGoalID(context.Background(), "alpha")
	require.NoError(t, err)
	_, err = svc.NextGoalID(context.Background(), "beta")
	require.NoError(t, err)

	assert.Equal(t, [][]string{{"al", "ut"}, {"al", "beta", "ut"}}, calls)
}
