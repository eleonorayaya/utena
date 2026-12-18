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

// kinds makes a field of each kind.
var kinds = []func(*theme.Theme, field.Options) field.Field{
	func(t *theme.Theme, o field.Options) field.Field { return field.NewInput(t, o) },
	func(t *theme.Theme, o field.Options) field.Field { return field.NewArea(t, o) },
}

func typed(f field.Field, s string) {
	for _, r := range s {
		f.Update(tuitest.Key(r))
	}
}

func TestTypingFillsTheFocusedFieldUnderItsLabel(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Label: "Reason"})
		f.Focus()
		typed(f, "abc")
		assert.Equal(t, "abc", f.Value())
		assert.Contains(t, ansi.Strip(f.View()), "Reason")
		assert.Contains(t, ansi.Strip(f.View()), "▎ abc")
	}
}

func TestAFieldIsTheLabelThenTheValueIndentedAndOnlyTheFocusedOneHasTheBar(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Label: "Reason", Initial: "abc"})
		lines := strings.Split(ansi.Strip(f.View()), "\n")
		assert.Equal(t, "Reason", lines[0])
		assert.Equal(t, "  abc", strings.TrimRight(lines[1], " "))
		f.Focus()
		assert.Equal(t, "▎ abc", strings.TrimRight(strings.Split(ansi.Strip(f.View()), "\n")[1], " "))
	}
}

func TestAChoiceShowsPlainTextAndArrowsOnlyWhileFocused(t *testing.T) {
	f := field.NewChoice(tuitest.PlainTheme(), field.Options{Label: "Project"}, []string{"a", "b"})
	assert.Equal(t, "Project\n  a", ansi.Strip(f.View()))
	f.Focus()
	assert.Equal(t, "Project\n▎ ◂ a ▸", ansi.Strip(f.View()))
}

func TestABlurredFieldTakesNoKeys(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Initial: "a"})
		typed(f, "bc")
		assert.Equal(t, "a", f.Value())
	}
}

func TestOnlyAOneLineFieldSendsOnEnter(t *testing.T) {
	assert.True(t, kinds[0](tuitest.PlainTheme(), field.Options{}).EnterSends())
	assert.False(t, kinds[1](tuitest.PlainTheme(), field.Options{}).EnterSends())
}

func TestAChoiceStartsOnItsInitialValueAndLeftAndRightMoveRoundTheList(t *testing.T) {
	f := field.NewChoice(tuitest.PlainTheme(), field.Options{Initial: "b"}, []string{"a", "b", "c"})
	f.Focus()
	assert.Equal(t, "b", f.Value())
	f.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	f.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	assert.Equal(t, "a", f.Value())
	f.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	assert.Equal(t, "c", f.Value())
}

func TestAChoiceOfNothingHasNoValueForValidateToRefuse(t *testing.T) {
	f := field.NewChoice(tuitest.PlainTheme(), field.Options{Validate: func(v string) error {
		if v == "" {
			return errors.New("nothing to choose")
		}
		return nil
	}}, nil)
	assert.False(t, f.Check())
	assert.Contains(t, ansi.Strip(f.View()), "nothing to choose")
}

func TestCheckKeepsTheReasonForTheView(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Validate: func(v string) error {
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
}

func TestAPasteAndCtrlVReachTheFocusedField(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{})
		f.Focus()
		f.Update(tea.PasteMsg{Content: "pasted"})
		assert.Equal(t, "pasted", f.Value())
		assert.NotNil(t, f.Update(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl}))
	}
}

func TestTheWidthCutsALongLine(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{})
		f.SetWidth(20)
		f.Focus()
		typed(f, strings.Repeat("x", 100))
		for _, line := range strings.Split(f.View(), "\n") {
			assert.LessOrEqual(t, ansi.StringWidth(line), 20)
		}
	}
}

func TestTheFieldDrawsWithTheThemeRoles(t *testing.T) {
	th := tuitest.Theme()
	for _, kind := range kinds {
		f := kind(th, field.Options{Label: "Reason", Initial: "abc", Validate: func(string) error { return errors.New("no") }})
		f.Focus()
		f.Check()
		got := f.View()
		assert.Contains(t, got, th.Fg(theme.RoleTextMuted).Render("Reason"), "label")
		assert.Contains(t, got, th.Fg(theme.RoleBrand).Background(th.Color(theme.RoleBgRaised)).Render("▎"), "bar")
		assert.Contains(t, got, "abc", "text")
		assert.Contains(t, got, th.Fg(theme.RoleCursor).Reverse(true).Render(" "), "cursor")
		assert.Contains(t, got, th.Fg(theme.RoleError).Render("no"), "error")
	}
}
