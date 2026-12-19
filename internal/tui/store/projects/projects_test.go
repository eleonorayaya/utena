package projects_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestListLoadsTheNamesAndTheAnswerFillsTheStore(t *testing.T) {
	s, cmd := projects.New(tuitest.NewFakeProjects("ut", "other")).List()
	assert.True(t, s.Loading())
	assert.False(t, s.Loaded())
	require.NotNil(t, cmd)
	s, _ = s.Update(cmd())
	assert.False(t, s.Loading())
	assert.True(t, s.Loaded())
	assert.Equal(t, []string{"ut", "other"}, s.Names())
}

func TestAFailedReadKeepsTheNamesAndTheError(t *testing.T) {
	s, _ := projects.New(nil).Update(projects.Listed{Names: []string{"ut"}})
	s, _ = s.Update(projects.Listed{Err: errors.New("down")})
	assert.Equal(t, []string{"ut"}, s.Names())
	assert.EqualError(t, s.Fetch().Err(), "down")
}

func TestAGoodReadSetsTheLastGoodTimeAndClearsTheErrorAndAFailedOneKeepsTheTime(t *testing.T) {
	s, _ := projects.New(nil).Update(projects.Listed{Err: errors.New("down")})
	assert.Error(t, s.Fetch().Err())
	assert.True(t, s.Fetch().At().IsZero())

	s, _ = s.Update(projects.Listed{Names: []string{"ut"}})
	assert.NoError(t, s.Fetch().Err())
	at := s.Fetch().At()
	assert.False(t, at.IsZero())

	s, _ = s.Update(projects.Listed{Err: errors.New("down again")})
	assert.Error(t, s.Fetch().Err())
	assert.Equal(t, at, s.Fetch().At())
}

func TestWithNoClientListDoesNothing(t *testing.T) {
	s, cmd := projects.New(nil).List()
	assert.Nil(t, cmd)
	assert.False(t, s.Loading())
}
