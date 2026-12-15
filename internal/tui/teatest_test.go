package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// goldenPage is the page the frame is driven with: two bar keys, one more under ?.
type goldenPage struct{}

func (goldenPage) Title() string { return "Today" }
func (goldenPage) Keys() keymap.KeyMap {
	a, b, c := keymap.Bind("n", "next", "n"), keymap.Bind("enter", "open", "enter"), keymap.Bind("a", "approve", "a")
	return keymap.PageKeys{Short: []key.Binding{a, b}, Full: [][]key.Binding{{a, b, c}}}
}
func (p goldenPage) Update(tea.Msg) (common.Page, tea.Cmd) { return p, nil }
func (goldenPage) View(c common.Context) string {
	return c.Theme.Fg(theme.RoleText).Render(strings.Repeat("word ", 60)) + "\n" + c.Theme.Bold(theme.RoleBrand).Render("Needs you")
}

func press(code rune) tea.KeyPressMsg {
	if code == tea.KeyEscape {
		return tea.KeyPressMsg{Code: code}
	}
	return tea.KeyPressMsg{Code: code, Text: string(code)}
}

func contains(s string) func([]byte) bool {
	return func(b []byte) bool { return strings.Contains(string(b), s) }
}

// drive runs the frame as a program at the given size, sends the messages, waits for the program to quit and
// returns the frame as it was drawn last.
func drive(t *testing.T, opts Options, need, w, h int, msgs ...tea.Msg) string {
	t.Helper()
	m := New(opts)
	m.Need = need
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(w, h))
	for _, m := range msgs {
		tm.Send(m)
	}
	tm.Send(tea.QuitMsg{})
	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	return final.render()
}

// TestFrameGolden compares the frame's exact output (colours included) with the golden files in testdata:
// light and dark, four widths, the page and the ? overlay. The files hold what the frame drew before it was
// split into components; run with -update to write them again on purpose.
func TestFrameGolden(t *testing.T) {
	for _, base := range []string{"light", "dark"} {
		for _, w := range []int{46, 80, 120, 210} {
			for _, mode := range []string{"page", "help"} {
				t.Run(fmt.Sprintf("%s-%d-%s", base, w, mode), func(t *testing.T) {
					opts := Options{Root: goldenPage{}, Theme: config.Theme{Base: base}, Warning: "theme.json: 2 values ignored"}
					var msgs []tea.Msg
					if mode == "help" {
						msgs = append(msgs, press('?'))
					}
					teatest.RequireEqualOutput(t, []byte(drive(t, opts, 5, w, 24, msgs...)))
				})
			}
		}
	}
}

func TestKeysDriveTheFrame(t *testing.T) {
	tm := teatest.NewTestModel(t, New(Options{Root: goldenPage{}, NoColor: true}), teatest.WithInitialTermSize(100, 24))
	teatest.WaitFor(t, tm.Output(), contains("n next"))
	tm.Send(press('?'))
	teatest.WaitFor(t, tm.Output(), contains("Everywhere"))
	tm.Send(press(tea.KeyEscape))
	teatest.WaitFor(t, tm.Output(), contains("n next"))
	tm.Send(press('q'))
	final := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	assert.False(t, final.overlay)
}

func TestCtrlCQuitsFromTheOverlay(t *testing.T) {
	tm := teatest.NewTestModel(t, New(Options{Root: goldenPage{}, NoColor: true}), teatest.WithInitialTermSize(80, 20))
	tm.Send(press('?'))
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	final := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	assert.True(t, final.overlay)
}
