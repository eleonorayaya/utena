package help_test

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/help"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var (
	closeKey = keymap.Bind("?", "close", "?", "esc")
	quitKey  = keymap.Bind("q", "quit", "q")
)

func sections() []help.Section {
	next, open, approve := keymap.Bind("n", "next", "n"), keymap.Bind("enter", "open", "enter"), keymap.Bind("a", "approve", "a")
	off := keymap.Bind("x", "hidden", "x")
	off.SetEnabled(false)
	return []help.Section{
		{Title: "Keys", Groups: [][]key.Binding{{next, open}, {approve, off}}},
		{Title: "Nothing", Groups: nil},
		{Title: "Everywhere", Groups: [][]key.Binding{{keymap.Bind("?", "show or hide all keys", "?"), quitKey}}},
	}
}

// host runs the overlay as a program and records what it asked of the frame.
func host(th *theme.Theme, warning string, acts *[]common.Action) *tuitest.Host {
	var o common.Overlay = help.New(sections(), warning, closeKey, quitKey)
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

func TestHelpGolden(t *testing.T) {
	var acts []common.Action
	tuitest.Golden(t, "sections", host(tuitest.Theme(), "", &acts))
	assert.Empty(t, acts)
}

func TestTheWarningIsListedAfterTheKeys(t *testing.T) {
	var acts []common.Action
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), "theme.json: 2 values ignored", &acts), 80, 20).(*tuitest.Host)
	require.True(t, ok)
	assert.True(t, strings.HasSuffix(ansi.Strip(h.Frame()), "! theme.json: 2 values ignored"))
}

func TestHelpClosesOnItsCloseKeysAndQuitsOnQuit(t *testing.T) {
	var acts []common.Action
	h := host(tuitest.PlainTheme(), "", &acts)
	tuitest.Run(t, h, 80, 20, tuitest.Key('?'), tuitest.Key(tea.KeyEscape), tuitest.Key('q'), tuitest.Key('n'))
	require.Len(t, acts, 3, "the other key is swallowed")
	assert.Equal(t, common.Action{Close: true}, acts[0])
	assert.Equal(t, common.Action{Close: true}, acts[1])
	assert.Equal(t, common.Action{Msg: tea.QuitMsg{}}, acts[2])
}

func TestHelpKeyBarIsCloseAndQuit(t *testing.T) {
	keys := help.New(nil, "", closeKey, quitKey).Keys().ShortHelp()
	assert.Equal(t, []key.Binding{closeKey, quitKey}, keys)
}
