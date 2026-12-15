// Package tuitest holds the helpers the TUI's tests share: a program runner on teatest, key messages, a host
// that lets a component run as a tea.Model, the golden helpers and the fake clients of the stores.
package tuitest

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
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

// Start runs m as a program on a terminal of w by h and returns the handle to send it messages. Stop it with
// its Quit.
func Start(t *testing.T, m tea.Model, w, h int) *teatest.TestModel {
	t.Helper()
	return teatest.NewTestModel(t, m, teatest.WithInitialTermSize(w, h))
}

// Host runs a component as a tea.Model: OnMsg is its Update, Draw its View.
type Host struct {
	Theme *theme.Theme
	OnMsg func(msg tea.Msg) tea.Cmd
	Draw  func(t *theme.Theme) string
	// Start, when set, is the command the program runs first.
	Start func() tea.Cmd
	mu    sync.Mutex
}

func (h *Host) Init() tea.Cmd {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.Start == nil {
		return nil
	}
	return h.Start()
}

func (h *Host) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.OnMsg == nil {
		return h, nil
	}
	return h, h.OnMsg(msg)
}

func (h *Host) View() tea.View { return tea.NewView(h.Frame()) }

// Frame is what the host draws now. It is safe to call while the program runs.
func (h *Host) Frame() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.Draw(h.Theme)
}

// WaitFrame waits until what the host draws contains s. The terminal output is a stream of cursor moves and
// partial redraws, so a test that wants a state waits on the host, not on the output.
func WaitFrame(t *testing.T, h *Host, s string) {
	t.Helper()
	require.Eventually(t, func() bool { return strings.Contains(h.Frame(), s) }, 5*time.Second, 5*time.Millisecond,
		"the frame never contained %q; it is %q", s, h.Frame())
}

// Theme is the theme every golden is taken in: the light half of the built-in colours (Sylveon). The other half
// and the file overrides are covered once, in theme's own tests.
func Theme() *theme.Theme { return theme.New(config.Theme{Base: "light"}, false, false) }

// PlainTheme paints nothing, for tests that check text.
func PlainTheme() *theme.Theme { return theme.New(config.Theme{}, false, true) }

// Golden runs the host as a program 80 columns wide, sends the messages and compares what it draws, colours
// included, with testdata/<test name>/<name>.golden. Run the test with -update to write the file; a change to a
// golden is reviewed as design. A golden is one case; a fact that needs no picture is a plain assertion.
func Golden(t *testing.T, name string, h *Host, msgs ...tea.Msg) { GoldenAt(t, name, 80, h, msgs...) }

// GoldenAt is Golden at another width, for the rare case whose layout changes there (a stacked row, a hidden
// column). The file is <name>-<width>.golden.
func GoldenAt(t *testing.T, name string, width int, h *Host, msgs ...tea.Msg) {
	t.Helper()
	if width != 80 {
		name = fmt.Sprintf("%s-%d", name, width)
	}
	t.Run(name, func(t *testing.T) {
		final, ok := Run(t, h, width, 12, msgs...).(*Host)
		require.True(t, ok)
		teatest.RequireEqualOutput(t, []byte(final.Frame()))
	})
}
