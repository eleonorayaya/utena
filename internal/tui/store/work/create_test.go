package work_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestASecondCreateIsRefusedWhileOneIsInFlightAndTheAnswerFreesIt(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	s, cmd := work.New(fake).Create(api.NewWorkRequest{Title: "a"})
	require.NotNil(t, cmd)
	_, again := s.Create(api.NewWorkRequest{Title: "b"})
	assert.Nil(t, again, "no second call while one is in flight")
	assert.False(t, s.InFlight(""), "a create is not an item in flight")

	created, ok := cmd().(work.Created)
	require.True(t, ok)
	assert.Equal(t, []string{"new a  "}, fake.Calls())
	s, refresh := s.Update(created)
	assert.NotNil(t, refresh, "the list is read again")
	_, next := s.Create(api.NewWorkRequest{Title: "b"})
	assert.NotNil(t, next)
}

func TestAFailedCreateFreesTheStoreAndReadsNothing(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	fake.NewErr = errors.New("refused")
	s, cmd := work.New(fake).Create(api.NewWorkRequest{Title: "a"})
	s, refresh := s.Update(cmd())
	assert.Nil(t, refresh)
	_, next := s.Create(api.NewWorkRequest{Title: "b"})
	assert.NotNil(t, next)
}
