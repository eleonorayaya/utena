package toast_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/toast"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// host runs the toast line as a program, given a toasts store that was sent the toasts.
func host(th *theme.Theme, ts ...toasts.Toast) *tuitest.Host {
	var m toast.Model
	var s toasts.Store
	for _, n := range ts {
		s, _ = s.Update(n)
	}
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			m, cmd = m.Update(msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return m.View(t, s) },
	}
}

func text(t *testing.T, width int, ts ...toasts.Toast) string {
	t.Helper()
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), ts...), width, 4).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(h.Frame())
}

func TestToastGolden(t *testing.T) {
	tuitest.Golden(t, "error", host(tuitest.Theme(), toasts.Toast{Text: "Could not approve ut-1", Err: errors.New("the server is not reachable")}))
}

func TestTheNewestToastIsShownAndNothingWithoutOne(t *testing.T) {
	assert.Equal(t, "", text(t, 80))
	assert.Equal(t, "Approved ut-2", text(t, 80, toasts.Toast{Text: "Approved ut-1"}, toasts.Toast{Text: "Approved ut-2"}))
}

func TestALongToastIsCutToTheWidth(t *testing.T) {
	got := text(t, 20, toasts.Toast{Text: "Could not approve ut-1", Err: errors.New("boom")})
	assert.LessOrEqual(t, ansi.StringWidth(got), 20)
}
