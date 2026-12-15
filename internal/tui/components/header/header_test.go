package header_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/header"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/news"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// host runs a header as a program: the size the program starts with reaches it as a tea.WindowSizeMsg, as the
// frame sends it. It is given a work store in which need tasks await the caller's approval.
func host(th *theme.Theme, title string, need int, seen string) *tuitest.Host {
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
		Draw: func(t *theme.Theme) string { return m.View(t, title, w, seen) },
	}
}

func text(t *testing.T, title string, need int, seen string, width int) string {
	t.Helper()
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), title, need, seen), width, 4).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(h.Frame())
}

func TestHeaderGolden(t *testing.T) {
	tuitest.Golden(t, "with-count", host(tuitest.Theme(), "Today", 5, ""))
	tuitest.GoldenAt(t, "long-location", 46, host(tuitest.Theme(), "A very long location that has to give way to the count", 12, ""))
}

func TestTheCountIsWhatAwaitsTheCallerInTheWorkStore(t *testing.T) {
	assert.Equal(t, "Today", text(t, "Today", 0, news.Notes.ID, 40))
	assert.Equal(t, "Today                  ◆ 12 need you", text(t, "Today", 12, news.Notes.ID, 36))
}

func TestTheHintShowsOnlyWhileUnread(t *testing.T) {
	assert.Equal(t, "Today", text(t, "Today", 0, news.Notes.ID, 40))
	assert.Equal(t, "Today                   ✦ what’s new", text(t, "Today", 0, "", 36))
	assert.Equal(t, "Today     ✦ what’s new  ◆ 2 need you", text(t, "Today", 2, "", 36))
}
