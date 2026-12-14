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
)

// goldenPage is the page the frame is driven with: two bar keys, one more under ?.
type goldenPage struct{}

func (goldenPage) Title() string { return "Today" }
func (goldenPage) Keys() KeyMap {
	a, b, c := Bind("n", "next", "n"), Bind("enter", "open", "enter"), Bind("a", "approve", "a")
	return PageKeys{Short: []key.Binding{a, b}, Full: [][]key.Binding{{a, b, c}}}
}
func (p goldenPage) Update(tea.Msg) (Page, tea.Cmd) { return p, nil }
func (goldenPage) View(c Context) string {
	return c.Theme.Fg(RoleText).Render(strings.Repeat("word ", 60)) + "\n" + c.Theme.Bold(RoleBrand).Render("Needs you")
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
func drive(t *testing.T, opts Options, w, h int, msgs ...tea.Msg) string {
	t.Helper()
	tm := teatest.NewTestModel(t, New(opts), teatest.WithInitialTermSize(w, h))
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
					msgs := []tea.Msg{NeedMsg{N: 5}}
					if mode == "help" {
						msgs = append(msgs, press('?'))
					}
					teatest.RequireEqualOutput(t, []byte(drive(t, opts, w, 24, msgs...)))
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
