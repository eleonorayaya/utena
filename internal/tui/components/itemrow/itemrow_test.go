package itemrow_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/itemrow"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var row = itemrow.Row{Lead: status.Progress, Title: "Agent identity", Meta: "3 of 5", Sub: status.Working, Line: "builder on Word list · 12m"}

func host(th *theme.Theme, r itemrow.Row) *tuitest.Host {
	var m itemrow.Model
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			m, cmd = m.Update(msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return m.View(t, r) },
	}
}

func lines(t *testing.T, r itemrow.Row, width int) []string {
	t.Helper()
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), r), width, 4).(*tuitest.Host)
	require.True(t, ok)
	return strings.Split(ansi.Strip(h.Frame()), "\n")
}

func TestARowIsTwoLinesTheMetaAtTheRight(t *testing.T) {
	assert.Equal(t, []string{
		"  ◐ Agent identity" + strings.Repeat(" ", 16) + "3 of 5",
		"    ⠋ builder on Word list · 12m",
	}, lines(t, row, 40))
}

func TestTheSelectedRowHasABarAndNoLineIsWiderThanTheWidth(t *testing.T) {
	r := row
	r.Selected = true
	got := lines(t, r, 20)
	assert.Equal(t, "▍ ◐ Agent id… 3 of 5", got[0])
	assert.LessOrEqual(t, ansi.StringWidth(got[1]), 20)
}

func TestARowGolden(t *testing.T) {
	r := row
	r.Selected = true
	tuitest.Golden(t, "selected", host(tuitest.Theme(), r))
}
