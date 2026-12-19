package header_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/header"
	"github.com/eleonorayaya/utena/internal/tui/components/needsyou"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// host runs a header as a program: the size the program starts with reaches it as a tea.WindowSizeMsg, as the
// frame sends it. It is given a work store in which need tasks await the caller's approval.
func host(th *theme.Theme, title string, need int) *tuitest.Host {
	var m header.Model
	w, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	w, _ = w.Update(work.Listed{List: tuitest.Approvals(need)})
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			m, cmd = m.Update(msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return m.View(t, title, w) },
	}
}

func text(t *testing.T, title string, need, width int) string {
	t.Helper()
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), title, need), width, 4).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(h.Frame())
}

func TestTheLocationIsOnTheLeftAndTheCountOnTheRightEdge(t *testing.T) {
	got := text(t, "Today", 5, 80)
	assert.Equal(t, 80, ansi.StringWidth(got))
	assert.True(t, strings.HasPrefix(got, "utena  Today "), got)
	assert.True(t, strings.HasSuffix(got, "  ◆ 5 need you"), got)
}

func TestALongLocationIsCutWithAnEllipsisAndTheCountStaysWhole(t *testing.T) {
	got := text(t, "A very long location that has to give way to the count", 12, 52)
	assert.Equal(t, "utena  A very long location that has … ◆ 12 need you", got)
}

func TestTheLocationIsStrongAndTheCountIsTheNeedsYouCount(t *testing.T) {
	th := tuitest.RoleTheme()
	h, ok := tuitest.Run(t, host(th, "Today", 5), 80, 4).(*tuitest.Host)
	require.True(t, ok)
	tuitest.RequireBold(t, th, h.Frame(), theme.RoleTextStrong, "Today")
	tuitest.RequireBold(t, th, h.Frame(), theme.RoleBrand, "utena")
	assert.Contains(t, h.Frame(), needsyou.Count(th, 5))
}

func TestTheCountIsWhatAwaitsTheCallerInTheWorkStore(t *testing.T) {
	assert.Equal(t, "utena  Today", text(t, "Today", 0, 40))
	assert.Equal(t, "utena  Today                           ◆ 12 need you", text(t, "Today", 12, 52))
	assert.Equal(t, "utena", text(t, "", 0, 40))
}

func TestOnAPhoneTheCountIsTheMarkAndTheNumber(t *testing.T) {
	assert.Equal(t, "utena  Today                              ◆ 12", text(t, "Today", 12, 46))
}
