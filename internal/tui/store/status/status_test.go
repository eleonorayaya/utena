package status_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/status"
)

type event store.Outcome

func (e event) Outcome() store.Outcome { return store.Outcome(e) }

var t0 = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

func TestARefreshThatWorkedIsTheLastGoodTimeOfItsSource(t *testing.T) {
	s := status.New().Update(event{Source: "work", At: t0, Refresh: true})
	assert.Equal(t, t0, s.State().Source("work").LastOK)
	assert.False(t, s.State().Offline())
}

func TestAFailedRefreshMarksOfflineAndKeepsTheLastGoodTime(t *testing.T) {
	s := status.New().Update(event{Source: "work", At: t0, Refresh: true})
	s = s.Update(event{Source: "work", At: t0.Add(time.Minute), Err: errors.New("down"), Refresh: true})
	assert.True(t, s.State().Offline())
	assert.Equal(t, t0, s.State().Source("work").LastOK)
	s = s.Update(event{Source: "work", At: t0.Add(2 * time.Minute), Refresh: true})
	assert.False(t, s.State().Offline(), "the next success clears it")
}

func TestOneSourceFailingIsEnoughToBeOffline(t *testing.T) {
	s := status.New().Update(event{Source: "work", At: t0, Refresh: true})
	s = s.Update(event{Source: "agents", Err: errors.New("down"), Refresh: true})
	assert.True(t, s.State().Offline())
	assert.True(t, s.State().LastOK().IsZero(), "agents never worked")
}

func TestLastOKIsTheOldestOfTheSources(t *testing.T) {
	s := status.New().Update(event{Source: "work", At: t0.Add(time.Hour), Refresh: true})
	s = s.Update(event{Source: "agents", At: t0, Refresh: true})
	assert.Equal(t, t0, s.State().LastOK())
}

func TestAResultThatIsNotARefreshIsIgnored(t *testing.T) {
	s := status.New().Update(event{Source: "work", At: t0, Text: "Approved ut-1"})
	assert.True(t, s.State().Source("work").LastOK.IsZero())
}

func TestTheStateAPageHoldsDoesNotChange(t *testing.T) {
	s := status.New()
	before := s.State()
	s = s.Update(event{Source: "work", Err: errors.New("down"), Refresh: true})
	assert.False(t, before.Offline())
	assert.True(t, s.State().Offline())
}
