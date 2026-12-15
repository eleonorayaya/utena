package since_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/since"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func host(th *theme.Theme, done, blocked int) *tuitest.Host {
	var m since.Model
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			m, cmd = m.Update(msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return m.View(t, "22:40 yesterday", done, blocked) },
	}
}

func text(t *testing.T, done, blocked, width int) string {
	t.Helper()
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), done, blocked), width, 4).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(h.Frame())
}

func TestTheCountsAreOnTheLineOfWhenOnAWideColumnAndBelowItOnANarrowOne(t *testing.T) {
	assert.Equal(t, "Since 22:40 yesterday  4 done · 1 blocked", text(t, 4, 1, 60))
	assert.Equal(t, "Since 22:40 yesterday\n4 done · 1 blocked", text(t, 4, 1, 40))
}

func TestNothingToCountSaysNothingNew(t *testing.T) {
	assert.Equal(t, "Since 22:40 yesterday  nothing new", text(t, 0, 0, 60))
	assert.Equal(t, "Since 22:40 yesterday  2 done", text(t, 2, 0, 60))
}
