package field_test

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var kinds = []bool{false, true}

func typed(f *field.Model, s string) {
	for _, r := range s {
		f.Update(tuitest.Key(r))
	}
}

func TestTypingFillsTheFocusedFieldUnderItsLabel(t *testing.T) {
	for _, multiline := range kinds {
		f := field.New(tuitest.PlainTheme(), field.Options{Label: "Reason", Multiline: multiline})
		f.Focus()
		typed(f, "abc")
		assert.Equal(t, "abc", f.Value())
		assert.Contains(t, ansi.Strip(f.View()), "Reason")
		assert.Contains(t, ansi.Strip(f.View()), "▌ abc")
	}
}

func TestABlurredFieldTakesNoKeys(t *testing.T) {
	for _, multiline := range kinds {
		f := field.New(tuitest.PlainTheme(), field.Options{Initial: "a", Multiline: multiline})
		typed(f, "bc")
		assert.Equal(t, "a", f.Value())
	}
}

func TestCheckKeepsTheReasonForTheView(t *testing.T) {
	f := field.New(tuitest.PlainTheme(), field.Options{Validate: func(v string) error {
		if v == "" {
			return errors.New("a reason is needed")
		}
		return nil
	}})
	f.Focus()
	assert.False(t, f.Check())
	assert.Contains(t, ansi.Strip(f.View()), "a reason is needed")
	typed(f, "x")
	assert.True(t, f.Check())
	assert.NotContains(t, ansi.Strip(f.View()), "a reason is needed")
}

func TestAPasteAndCtrlVReachTheFocusedField(t *testing.T) {
	for _, multiline := range kinds {
		f := field.New(tuitest.PlainTheme(), field.Options{Multiline: multiline})
		f.Focus()
		f.Update(tea.PasteMsg{Content: "pasted"})
		assert.Equal(t, "pasted", f.Value())
		assert.NotNil(t, f.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl}))
	}
}

func TestTheWidthCutsALongLine(t *testing.T) {
	f := field.New(tuitest.PlainTheme(), field.Options{})
	f.SetWidth(20)
	f.Focus()
	typed(f, strings.Repeat("x", 100))
	for _, line := range strings.Split(f.View(), "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 20)
	}
}

func TestTheFieldDrawsWithTheThemeRoles(t *testing.T) {
	th := tuitest.Theme()
	for _, multiline := range kinds {
		f := field.New(th, field.Options{Label: "Reason", Initial: "abc", Multiline: multiline, Validate: func(string) error { return errors.New("no") }})
		f.Focus()
		f.Check()
		got := f.View()
		textStart := strings.TrimSuffix(th.Fg(theme.RoleText).Render("x"), "x\x1b[m")
		assert.Contains(t, got, th.Fg(theme.RoleTextSecondary).Render("Reason"), "label")
		assert.Contains(t, got, th.Fg(theme.RoleBrand).Render("▌ "), "prompt")
		assert.Contains(t, got, textStart+"abc", "text")
		assert.Contains(t, got, th.Fg(theme.RoleCursor).Reverse(true).Render(" "), "cursor")
		assert.Contains(t, got, th.Fg(theme.RoleError).Render("no"), "error")
	}
}
