package form_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// host runs a form as a program.
func host(th *theme.Theme, o form.Options) *tuitest.Host {
	f := form.New(th, o)
	return &tuitest.Host{
		Theme: th,
		OnMsg: f.Update,
		Draw:  func(*theme.Theme) string { return f.View() },
	}
}

func typed(s string) []tea.Msg {
	var msgs []tea.Msg
	for _, r := range s {
		msgs = append(msgs, tuitest.Key(r))
	}
	return msgs
}

func enter() tea.Msg  { return tea.KeyPressMsg{Code: tea.KeyEnter} }
func ctrlS() tea.Msg  { return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl} }
func escape() tea.Msg { return tuitest.Key(tea.KeyEscape) }

func frame(t *testing.T, h *tuitest.Host, msgs ...tea.Msg) string {
	t.Helper()
	final, ok := tuitest.Run(t, h, 40, 8, msgs...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(final.Frame())
}

func TestTypingFillsTheFieldUnderItsTitle(t *testing.T) {
	h := host(tuitest.PlainTheme(), form.Options{Title: "Reason"})
	got := frame(t, h, typed("abc")...)
	assert.Contains(t, got, "Reason")
	assert.Contains(t, got, "▌ abc")
}

// send sends the messages to a new form and returns what the last one asked for.
func send(o form.Options, msgs ...tea.Msg) tea.Msg {
	f := form.New(tuitest.PlainTheme(), o)
	var cmd tea.Cmd
	for _, m := range msgs {
		cmd = f.Update(m)
	}
	if cmd == nil {
		return nil
	}
	return cmd()
}

func TestEnterSendsTheValueWithItsTag(t *testing.T) {
	got := send(form.Options{Tag: "t1", Initial: "ab"}, append(typed("c"), enter())...)
	assert.Equal(t, form.Submitted{Tag: "t1", Value: "abc"}, got)
}

func TestEscCancelsWithItsTag(t *testing.T) {
	assert.Equal(t, form.Cancelled{Tag: "t1"}, send(form.Options{Tag: "t1"}, escape()))
}

func TestAMultilineFormTakesEnterAsANewlineAndSendsWithCtrlS(t *testing.T) {
	got := send(form.Options{Multiline: true}, append(append(typed("a"), enter()), append(typed("b"), ctrlS())...)...)
	assert.Equal(t, form.Submitted{Value: "a\nb"}, got)
}

func TestARefusedValueShowsItsReasonAndKeepsTheFormOpen(t *testing.T) {
	refuse := func(v string) error {
		if v == "" {
			return errors.New("a reason is needed")
		}
		return nil
	}
	o := form.Options{Validate: refuse}
	assert.Nil(t, send(o, enter()))
	h := host(tuitest.PlainTheme(), o)
	assert.Contains(t, frame(t, h, enter()), "a reason is needed")
	assert.IsType(t, form.Submitted{}, send(o, append(typed("x"), enter())...))
}

func TestAPasteReachesTheField(t *testing.T) {
	h := host(tuitest.PlainTheme(), form.Options{})
	assert.Contains(t, frame(t, h, tea.PasteMsg{Content: "pasted"}), "pasted")
}

func TestKeysAreSendAndCancel(t *testing.T) {
	one := form.New(tuitest.PlainTheme(), form.Options{})
	many := form.New(tuitest.PlainTheme(), form.Options{Multiline: true})
	assert.Equal(t, "enter", one.Keys().ShortHelp()[0].Help().Key)
	assert.Equal(t, "ctrl+s", many.Keys().ShortHelp()[0].Help().Key)
	assert.Equal(t, "esc", one.Keys().ShortHelp()[1].Help().Key)
}

func TestTheFormDrawsWithTheThemeRoles(t *testing.T) {
	th := tuitest.Theme()
	f := form.New(th, form.Options{Title: "Reason", Validate: func(string) error { return errors.New("no") }})
	f.Update(enter())
	got := f.View()
	assert.Contains(t, got, th.Fg(theme.RoleTextSecondary).Render("Reason"))
	assert.Contains(t, got, th.Fg(theme.RoleError).Render("no"))
}
