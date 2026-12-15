package toasts_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestAResultBecomesAPlainToast(t *testing.T) {
	s := toasts.New().Update(toasts.Toast{Text: "Approved ut-1"})
	n, ok := s.State().Last()
	require.True(t, ok)
	assert.Equal(t, "Approved ut-1", n.Text)
	assert.NoError(t, n.Err)
}

func TestAFailureBecomesAnErrorToast(t *testing.T) {
	s := toasts.New().Update(toasts.Toast{Text: "Could not approve ut-1", Err: errors.New("boom")})
	n, ok := s.State().Last()
	require.True(t, ok)
	assert.Equal(t, "Could not approve ut-1: boom", n.Text)
	assert.EqualError(t, n.Err, "boom")
}

func TestOnlyTheLastFewAreKeptAndAKeyPressDropsThemAll(t *testing.T) {
	s := toasts.New()
	for range 30 {
		s = s.Update(toasts.Toast{Text: "x"})
	}
	assert.Len(t, s.State().List(), 20)
	before := s.State()
	s = s.Update(tuitest.Key('j'))
	assert.Empty(t, s.State().List())
	assert.Len(t, before.List(), 20, "a state a page holds does not change")
	_, ok := s.State().Last()
	assert.False(t, ok)
}
