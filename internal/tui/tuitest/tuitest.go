// Package tuitest holds the helpers the TUI's tests share: a program runner on teatest, key messages, a host
// that lets a component run as a tea.Model, the two test themes and the role assertions.
package tuitest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Key is a key press of one character, or of esc for tea.KeyEscape.
func Key(code rune) tea.KeyPressMsg {
	if code == tea.KeyEscape {
		return tea.KeyPressMsg{Code: code}
	}
	return tea.KeyPressMsg{Code: code, Text: string(code)}
}

// CtrlC is the ctrl+c key press.
func CtrlC() tea.KeyPressMsg { return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl} }

// Contains is a teatest.WaitFor condition: the output so far contains s.
func Contains(s string) func([]byte) bool {
	return func(b []byte) bool { return strings.Contains(string(b), s) }
}

// Run runs m as a program on a terminal of w by h, sends the messages, waits for the program to quit and
// returns the model as it ended.
func Run(t *testing.T, m tea.Model, w, h int, msgs ...tea.Msg) tea.Model {
	t.Helper()
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(w, h))
	for _, msg := range msgs {
		tm.Send(msg)
	}
	tm.Send(tea.QuitMsg{})
	return tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second))
}

// Host runs a component as a tea.Model: OnMsg is its Update, Draw its View.
type Host struct {
	Theme *theme.Theme
	OnMsg func(msg tea.Msg) tea.Cmd
	Draw  func(t *theme.Theme) string
}

func (h *Host) Init() tea.Cmd { return nil }

func (h *Host) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if h.OnMsg == nil {
		return h, nil
	}
	return h, h.OnMsg(msg)
}

func (h *Host) View() tea.View { return tea.NewView(h.Frame()) }

// Frame is what the host draws now.
func (h *Host) Frame() string { return h.Draw(h.Theme) }

// Theme is the light half of the built-in colours.
func Theme() *theme.Theme { return theme.New(config.Theme{Base: "light"}, false, false) }

// Trimmed is a frame as text for comparing whole: no colour is checked here, the spaces ending each line and
// the blank lines ending the frame are dropped.
func Trimmed(frame string) string {
	lines := strings.Split(ansi.Strip(frame), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

// RoleTheme paints every role in a colour of its own, so a test can tell which role a piece of text was drawn in.
func RoleTheme() *theme.Theme {
	tokens := map[string]config.ThemeColor{}
	for i, r := range theme.Roles {
		c := fmt.Sprintf("#%02x%02x%02x", 10+i*8, 200-i*5, 30+i*6)
		tokens[string(r)] = config.ThemeColor{Light: c, Dark: c}
	}
	return theme.New(config.Theme{Base: "light", Tokens: tokens}, false, false)
}

// PlainTheme paints nothing, for tests that check text.
func PlainTheme() *theme.Theme { return theme.New(config.Theme{}, false, true) }

// RequireFg fails unless the frame draws text in the colour of role, as t.Fg(role) does.
func RequireFg(t *testing.T, th *theme.Theme, frame string, role theme.Role, text string) {
	t.Helper()
	require.Contains(t, frame, th.Fg(role).Render(text), "%q is not drawn in role %s", text, role)
}

// RequireBold is RequireFg for text drawn with t.Bold(role).
func RequireBold(t *testing.T, th *theme.Theme, frame string, role theme.Role, text string) {
	t.Helper()
	require.Contains(t, frame, th.Bold(role).Render(text), "%q is not drawn bold in role %s", text, role)
}
