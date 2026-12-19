package field_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

type cursored interface {
	field.Field
	Cursor() *tea.Cursor
}

func TestTheCursorIsABarInInsertModeAndABlockInNormalMode(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Label: "Reason"}).(cursored)
		assert.Nil(t, f.Cursor(), "an unfocused field has no cursor")
		f.Focus()
		typed(f, "abc")
		assert.Equal(t, tea.CursorBar, f.Cursor().Shape)
		f.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		assert.True(t, f.Normal())
		assert.Equal(t, tea.CursorBlock, f.Cursor().Shape)
		f.Update(tuitest.Key('i'))
		assert.Equal(t, tea.CursorBar, f.Cursor().Shape)
	}
}

func TestTheMarkerInAViewTakesNoWidthAndGivesTheCursorItsPlace(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Label: "Reason"})
		f.SetWidth(30)
		f.Focus()
		typed(f, "abc")
		view := f.View()
		frame, cur := field.ExtractCursor(view)
		assert.NotEqual(t, view, frame)
		assert.Equal(t, ansi.Strip(view), ansi.Strip(frame))
		for _, l := range strings.Split(view, "\n") {
			assert.Equal(t, ansi.StringWidth(ansi.Strip(l)), ansi.StringWidth(l))
		}
		if assert.NotNil(t, cur) {
			assert.Equal(t, tea.CursorBar, cur.Shape)
			assert.Equal(t, 1, cur.Position.Y)
			assert.Equal(t, 5, cur.Position.X)
		}
		f.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		_, cur = field.ExtractCursor(f.View())
		assert.Equal(t, tea.CursorBlock, cur.Shape)
		f.Blur()
		_, cur = field.ExtractCursor(f.View())
		assert.Nil(t, cur)
	}
}

func TestCentringAViewWithTheMarkerPlacesTheCursorAndLeavesTheText(t *testing.T) {
	for _, kind := range kinds {
		f := kind(tuitest.PlainTheme(), field.Options{Label: "Reason"})
		f.SetWidth(20)
		f.Focus()
		typed(f, "abc")
		plain := lipgloss.PlaceHorizontal(60, lipgloss.Center, ansi.Strip(f.View()))
		framed := lipgloss.PlaceHorizontal(60, lipgloss.Center, f.View())
		frame, cur := field.ExtractCursor(framed)
		assert.Equal(t, ansi.Strip(plain), ansi.Strip(frame))
		if assert.NotNil(t, cur) {
			assert.Equal(t, 20+5, cur.Position.X)
			assert.Equal(t, 1, cur.Position.Y)
		}
	}
}
