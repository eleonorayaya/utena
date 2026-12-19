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

// pageKeys are a page's keys, one of them disabled; globalKeys are the frame's.
func pageKeys() keymap.KeyMap {
	next, open, approve := keymap.Bind("n", "next", "n"), keymap.Bind("enter", "open", "enter"), keymap.Bind("a", "approve", "a")
	off := keymap.Bind("x", "hidden", "x")
	off.SetEnabled(false)
	return keymap.PageKeys{Full: [][]key.Binding{{next, open}, {approve, off}}}
}

var globalKeys = keymap.PageKeys{Full: [][]key.Binding{{keymap.Bind("?", "show or hide all keys", "?"), quitKey}}}

// host runs the overlay for the page's keys as a program and records the messages its commands send the frame.
func host(th *theme.Theme, page keymap.KeyMap, warning string, sent *[]tea.Msg) *tuitest.Host {
	var o common.Overlay = help.New(page, globalKeys, warning, closeKey, quitKey)
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			o, cmd = o.Update(msg)
			if cmd != nil {
				*sent = append(*sent, cmd())
			}
			return nil
		},
		Draw: func(t *theme.Theme) string { return o.View(t) },
	}
}

func TestHelpListsThePageKeysThenTheGlobalKeysEachUnderItsHeading(t *testing.T) {
	var acts []tea.Msg
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), pageKeys(), "", &acts), 80, 20).(*tuitest.Host)
	require.True(t, ok)
	assert.Equal(t, "Keys\n\n  n       next\n  enter   open\n  a       approve\n\nEverywhere\n\n  ?       show or hide all keys\n  q       quit", ansi.Strip(h.Frame()))
	assert.Empty(t, acts)
}

func TestHelpDrawsHeadingsKeysAndWordsInTheirRoles(t *testing.T) {
	var acts []tea.Msg
	th := tuitest.RoleTheme()
	h, ok := tuitest.Run(t, host(th, pageKeys(), "a warning", &acts), 80, 20).(*tuitest.Host)
	require.True(t, ok)
	f := h.Frame()
	tuitest.RequireBold(t, th, f, theme.RoleTextStrong, "Keys")
	tuitest.RequireFg(t, th, f, theme.RoleText, "n       ")
	tuitest.RequireFg(t, th, f, theme.RoleTextSecondary, "next")
	tuitest.RequireFg(t, th, f, theme.RoleSentBack, "!")
	tuitest.RequireFg(t, th, f, theme.RoleTextSecondary, "a warning")
}

func TestTheWarningIsListedAfterTheKeys(t *testing.T) {
	var acts []tea.Msg
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), pageKeys(), "theme.json: 2 values ignored", &acts), 80, 20).(*tuitest.Host)
	require.True(t, ok)
	assert.True(t, strings.HasSuffix(ansi.Strip(h.Frame()), "! theme.json: 2 values ignored"))
}

func TestHelpClosesOnItsCloseKeysAndQuitsOnQuit(t *testing.T) {
	var acts []tea.Msg
	h := host(tuitest.PlainTheme(), pageKeys(), "", &acts)
	tuitest.Run(t, h, 80, 20, tuitest.Key('?'), tuitest.Key(tea.KeyEscape), tuitest.Key('q'), tuitest.Key('n'))
	require.Len(t, acts, 3, "the other key is swallowed")
	assert.Equal(t, common.CloseOverlayMsg{}, acts[0])
	assert.Equal(t, common.CloseOverlayMsg{}, acts[1])
	assert.Equal(t, tea.QuitMsg{}, acts[2])
}

func TestHelpKeyBarIsCloseAndQuit(t *testing.T) {
	keys := help.New(keymap.NoKeys, globalKeys, "", closeKey, quitKey).Keys().ShortHelp()
	assert.Equal(t, []key.Binding{closeKey, quitKey}, keys)
}

func TestAPageWithNoKeysHasNoKeysSection(t *testing.T) {
	var acts []tea.Msg
	h, ok := tuitest.Run(t, host(tuitest.PlainTheme(), keymap.NoKeys, "", &acts), 80, 20).(*tuitest.Host)
	require.True(t, ok)
	assert.True(t, strings.HasPrefix(ansi.Strip(h.Frame()), "Everywhere"))
}
