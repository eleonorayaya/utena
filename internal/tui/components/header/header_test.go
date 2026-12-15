package header_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/components/header"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// host runs a header as a program: the size the program starts with reaches it as a tea.WindowSizeMsg,
// as the frame sends it.
func host(title string, need int) func(th *theme.Theme) *tuitest.Host {
	return func(th *theme.Theme) *tuitest.Host {
		m := header.New(title, need)
		return &tuitest.Host{
			Theme: th,
			OnMsg: func(msg tea.Msg) tea.Cmd {
				var cmd tea.Cmd
				m, cmd = m.Update(msg)
				return cmd
			},
			Draw: func(t *theme.Theme) string { return m.View(t) },
		}
	}
}

func TestHeaderGolden(t *testing.T) {
	tuitest.Matrix(t, "location-only", host("Today", 0))
	tuitest.Matrix(t, "with-count", host("Today", 5))
	tuitest.Matrix(t, "long-location", host("A very long location that has to give way to the count", 12))
}
