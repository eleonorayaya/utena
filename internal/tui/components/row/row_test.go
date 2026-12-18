package row_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/components/row"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func TestTheSelectedRowStartsWithTheBrandBarAndTheOthersWithBlanksOfTheSameWidth(t *testing.T) {
	th := tuitest.PlainTheme()
	assert.Equal(t, "▍ ", row.Bar(th, true))
	assert.Equal(t, "  ", row.Bar(th, false))
	assert.Equal(t, row.Width, len(row.Bar(th, false)))
}

func TestTheSelectedTitleIsBoldAndTheOthersAreNot(t *testing.T) {
	th := tuitest.RoleTheme()
	assert.Equal(t, th.Bold(theme.RoleTextStrong).Render("x"), row.Title(th, true, theme.RoleText).Render("x"))
	assert.Equal(t, th.Fg(theme.RoleText).Render("x"), row.Title(th, false, theme.RoleText).Render("x"))
	assert.Equal(t, th.Bold(theme.RoleTextStrong).Render("Tasks"), row.Section(th, "Tasks"))
}
