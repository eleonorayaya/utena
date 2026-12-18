package status_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var kinds = []status.Kind{status.Open, status.Needs, status.Progress, status.Done, status.Blocked, status.SentBack, status.External, status.Paused}

func host(th *theme.Theme) *tuitest.Host {
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(tea.Msg) tea.Cmd { return nil },
		Draw: func(t *theme.Theme) string {
			out := ""
			for _, k := range kinds {
				out += status.View(t, k) + "  " + status.Glyph(t, k) + "\n"
			}
			return out
		},
	}
}

func TestEveryStateGolden(t *testing.T) {
	tuitest.Golden(t, "light", host(tuitest.Theme()))
}

func TestNoColorKeepsTheGlyphAndTheWord(t *testing.T) {
	th := tuitest.PlainTheme()
	assert.Equal(t, "◆ needs you", status.View(th, status.Needs))
	assert.Equal(t, "‖ paused", status.View(th, status.Paused))
	for _, k := range kinds {
		assert.Equal(t, ansi.Strip(status.View(th, k)), status.View(th, k))
	}
}

func TestAnItemShowsTheStateItsFieldsGive(t *testing.T) {
	for name, tc := range map[string]struct {
		it   api.WorkItem
		want status.Kind
	}{
		"closed":      {api.WorkItem{Status: "closed", Done: true}, status.Done},
		"awaits":      {api.WorkItem{Status: "in_progress", Done: true}, status.Needs},
		"blocked":     {api.WorkItem{Status: "blocked"}, status.Blocked},
		"in progress": {api.WorkItem{Status: "in_progress"}, status.Progress},
		"open":        {api.WorkItem{Status: "open"}, status.Open},
	} {
		assert.Equal(t, tc.want, status.Of(tc.it), name)
	}
}
