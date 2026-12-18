package toasts_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func update(s toasts.Store, msgs ...tea.Msg) toasts.Store {
	for _, m := range msgs {
		s, _ = s.Update(m)
	}
	return s
}

func TestANewToastReplacesTheOneShown(t *testing.T) {
	_, ok := toasts.Store{}.Toast()
	assert.False(t, ok)
	boom := errors.New("boom")
	got, ok := update(toasts.Store{}, toasts.Toast{Text: "Approved ut-1"}, toasts.Toast{Text: "Could not approve ut-2", Err: boom}).Toast()
	assert.True(t, ok)
	assert.Equal(t, toasts.Toast{Text: "Could not approve ut-2", Err: boom}, got)
}

func TestFailuresOfOneKeyPressAreListedTogether(t *testing.T) {
	boom := errors.New("boom")
	s := update(toasts.Store{}, toasts.Toast{Text: "one", Err: boom}, toasts.Toast{Text: "two", Err: boom})
	assert.Len(t, s.All(), 2)
	s = update(s, toasts.Toast{Text: "Approved ut-1"})
	assert.Equal(t, []toasts.Toast{{Text: "Approved ut-1"}}, s.All())
}

func TestAKeyPressClearsTheToast(t *testing.T) {
	s := update(toasts.Store{}, toasts.Toast{Text: "Approved ut-1"}, tuitest.Key('j'))
	_, ok := s.Toast()
	assert.False(t, ok)
}

func TestOtherMessagesChangeNothing(t *testing.T) {
	s, cmd := update(toasts.Store{}, toasts.Toast{Text: "one"}).Update(tea.WindowSizeMsg{Width: 80})
	assert.Nil(t, cmd)
	got, ok := s.Toast()
	assert.True(t, ok)
	assert.Equal(t, "one", got.Text)
}
