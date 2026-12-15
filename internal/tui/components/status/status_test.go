package status_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestEachStateHasItsGlyph(t *testing.T) {
	th := tuitest.PlainTheme()
	assert.Equal(t, "◐", ansi.Strip(status.View(th, status.Progress)))
	assert.Equal(t, "⠋", ansi.Strip(status.View(th, status.Working)))
	assert.Equal(t, "!", ansi.Strip(status.View(th, status.Blocked)))
}
