package notices_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/notices"
)

type event store.Outcome

func (e event) Outcome() store.Outcome { return store.Outcome(e) }

func TestAResultBecomesAPlainNotice(t *testing.T) {
	s := notices.New().Update(event{Source: "work", Text: "Approved ut-1"})
	n, ok := s.State().Last()
	require.True(t, ok)
	assert.Equal(t, "Approved ut-1", n.Text)
	assert.NoError(t, n.Err)
}

func TestAFailureBecomesAnErrorNoticeWithTheActionToRetry(t *testing.T) {
	s := notices.New().Update(event{Source: "work", Text: "Could not approve ut-1", Err: errors.New("boom"), Retry: "approve ut-1"})
	n, ok := s.State().Last()
	require.True(t, ok)
	assert.Equal(t, "Could not approve ut-1: boom", n.Text)
	assert.EqualError(t, n.Err, "boom")
	assert.Equal(t, "approve ut-1", n.Retry)
}

func TestARefreshIsQuiet(t *testing.T) {
	s := notices.New().Update(event{Source: "work", Refresh: true, Err: errors.New("down")})
	assert.Empty(t, s.State().List())
	s = s.Update(event{Source: "work", At: time.Now()})
	assert.Empty(t, s.State().List(), "an outcome with nothing to say too")
}

func TestOnlyTheLastFewAreKeptAndDismissDropsThemAll(t *testing.T) {
	s := notices.New()
	for range 30 {
		s = s.Update(event{Text: "x"})
	}
	assert.Len(t, s.State().List(), 20)
	before := s.State()
	s = s.Dismiss()
	assert.Empty(t, s.State().List())
	assert.Len(t, before.List(), 20, "a state a page holds does not change")
	_, ok := s.State().Last()
	assert.False(t, ok)
}
