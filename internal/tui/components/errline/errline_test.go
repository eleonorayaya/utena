package errline_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/errline"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func view(w int, text string) string {
	var m errline.Model
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: 1})
	return ansi.Strip(m.View(tuitest.PlainTheme(), text))
}

func TestTheErrorAndRRetry(t *testing.T) {
	assert.Equal(t, "boom   r retry", view(40, "boom"))
}

func TestNoTextDrawsNothing(t *testing.T) {
	assert.Equal(t, "", view(40, ""))
}

func TestALongErrorIsCutToTheWidth(t *testing.T) {
	assert.Equal(t, 20, ansi.StringWidth(view(20, "a very long error that cannot fit")))
}
