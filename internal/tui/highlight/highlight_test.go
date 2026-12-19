package highlight_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/highlight"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

func TestLineCutsAGoLineIntoSpansOfTheRolesOfItsTokens(t *testing.T) {
	spans := highlight.Line("a.go", `return "x" // why`)
	var text string
	roles := map[string]theme.Role{}
	for _, s := range spans {
		text += s.Text
		roles[s.Text] = s.Role
	}
	assert.Equal(t, `return "x" // why`, text)
	assert.Equal(t, theme.RoleMark, roles["return"])
	assert.Equal(t, theme.RoleSynString, roles[`"x"`])
	assert.Equal(t, theme.RoleTextFaint, roles["// why"])
}

func TestAFileWithNoLexerIsOnePlainSpan(t *testing.T) {
	assert.Equal(t, []highlight.Span{{Text: "a b", Role: theme.RoleText}}, highlight.Line("data.unknownext", "a b"))
}
