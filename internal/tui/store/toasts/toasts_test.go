package toasts_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func TestFailuresShownTogetherAreListedAndASuccessReplacesThem(t *testing.T) {
	boom := errors.New("boom")
	s := update(toasts.Store{}, toasts.Toast{Text: "one", Err: boom}, toasts.Toast{Text: "two", Err: boom})
	assert.Len(t, s.All(), 2)
	s = update(s, toasts.Toast{Text: "Approved ut-1"})
	assert.Equal(t, []toasts.Toast{{Text: "Approved ut-1"}}, s.All())
}

func TestAKeyPressKeepsTheToastUntilItExpires(t *testing.T) {
	s := update(toasts.Store{}, toasts.Toast{Text: "Could not approve ut-1"}, tuitest.Key('j'))
	_, ok := s.Toast()
	assert.True(t, ok)
	cmd := s.Expiry()
	require.NotNil(t, cmd)
}

func TestAToastExpiresButNotWhenANewerOneReplacedIt(t *testing.T) {
	s := update(toasts.Store{}, toasts.Toast{Text: "one"})
	first := s.Expiry()
	s = update(s, toasts.Toast{Text: "two"})
	// The tick for "one" is for an older toast: "two" stays.
	s = update(s, expired(t, first))
	got, ok := s.Toast()
	assert.True(t, ok)
	assert.Equal(t, "two", got.Text)
	s = update(s, expired(t, s.Expiry()))
	_, ok = s.Toast()
	assert.False(t, ok)
}

// expired runs the expiry command with no wait and gives its message.
func expired(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	msg := cmd()
	require.NotNil(t, msg)
	return msg
}

func TestOtherMessagesChangeNothing(t *testing.T) {
	s, cmd := update(toasts.Store{}, toasts.Toast{Text: "one"}).Update(tea.WindowSizeMsg{Width: 80})
	assert.Nil(t, cmd)
	got, ok := s.Toast()
	assert.True(t, ok)
	assert.Equal(t, "one", got.Text)
}
