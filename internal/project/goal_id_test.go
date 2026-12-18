package project_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/project"
)

func newGoalIDs(t *testing.T, projects map[string]string) *project.Service {
	t.Helper()
	store, _, add := seedHost(t)
	for name, prefix := range projects {
		add(name, prefix)
	}
	return project.NewService(store, nil, nil, nil, nil)
}

func TestService_NextGoalIDCountsPerPrefix(t *testing.T) {
	t.Parallel()
	svc := newGoalIDs(t, map[string]string{"alpha": "al", "beta": "beta"})
	ctx := context.Background()

	var got []string
	for _, name := range []string{"alpha", "alpha", "beta", "alpha"} {
		id, err := svc.NextGoalID(ctx, name)
		require.NoError(t, err)
		got = append(got, id)
	}

	assert.Equal(t, []string{"al-1", "al-2", "beta-1", "al-3"}, got)
}

func TestService_NextGoalIDGivesNoNumberTwiceUnderConcurrentCalls(t *testing.T) {
	t.Parallel()
	svc := newGoalIDs(t, map[string]string{"alpha": "al"})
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
}

func TestService_NextGoalIDRefusesAProjectWithNoPrefix(t *testing.T) {
	t.Parallel()
	svc := newGoalIDs(t, map[string]string{"9lives": ""})

	_, err := svc.NextGoalID(context.Background(), "9lives")

	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	assert.Equal(t, apperror.Invalid, app.Category)
	assert.Contains(t, app.Message, "project 9lives has no goal-id prefix")
}
