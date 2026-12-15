package news_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/news"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var closeKey = keymap.Bind("W", "close", "W", "esc")

var release = news.Release{ID: "r1", Items: []string{
	"A calmer layout: one centred column, a short key bar, all keys under ?",
	"Short one",
}}

// host runs the overlay as a program and records what it asked of the frame.
func host(th *theme.Theme, acts *[]common.Action) *tuitest.Host {
	var o common.Overlay = news.New(release, closeKey)
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var act common.Action
			o, act = o.Update(msg)
			if act != (common.Action{}) {
				*acts = append(*acts, act)
			}
			return nil
		},
		Draw: func(t *theme.Theme) string { return o.View(t) },
	}
}

func TestNewsGolden(t *testing.T) {
	var acts []common.Action
	tuitest.Golden(t, "items", host(tuitest.Theme(), &acts))
}

func TestLongItemsWrapUnderTheirText(t *testing.T) {
	var acts []common.Action
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), &acts), 30, 12).(*tuitest.Host)
	require.True(t, ok)
	for _, l := range strings.Split(ansi.Strip(h.Frame()), "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(l), 30, l)
	}
}

func TestItClosesOnItsCloseKeysAndSwallowsTheRest(t *testing.T) {
	var acts []common.Action
	tuitest.Run(t, host(tuitest.PlainTheme(), &acts), 80, 12, tuitest.Key('W'), tuitest.Key(tea.KeyEscape), tuitest.Key('n'))
	assert.Equal(t, []common.Action{{Close: true}, {Close: true}}, acts)
}
