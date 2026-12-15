package heading_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/heading"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestAHeadingIsItsText(t *testing.T) {
	assert.Equal(t, "In progress", ansi.Strip(heading.View(tuitest.PlainTheme(), "In progress")))
}
