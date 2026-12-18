package field_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestPicksTogglesWithSpaceAndMovesWithUpAndDown(t *testing.T) {
	f := field.NewPicks(tuitest.PlainTheme(), field.Options{Label: "Blocked by"}, []field.Pick{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}})
	assert.Equal(t, "Blocked by\n  [ ] A\n  [ ] B", ansi.Strip(f.View()))
	f.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	assert.Empty(t, f.Value(), "a blurred field takes no keys")
	f.Focus()
	f.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	f.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	f.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	assert.Equal(t, "a,b", f.Value())
	assert.Equal(t, "Blocked by\n▎   [x] A\n▎ ▸ [x] B", ansi.Strip(f.View()))
	f.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	assert.Equal(t, "a", f.Value())
}
