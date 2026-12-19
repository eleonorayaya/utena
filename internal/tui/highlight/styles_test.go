package highlight

import (
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Green and red belong to the tint and the sign of a diff line, so only the tokens of a diff file may take them.
func TestNoSyntaxTokenTakesAGreenOrRedRoleExceptDiffFileTokens(t *testing.T) {
	for tt := range chroma.StandardTypes {
		switch tt {
		case chroma.GenericDeleted, chroma.GenericInserted:
			continue
		}
		switch r := of(tt).role; r {
		case theme.RoleAdded, theme.RoleRemoved, theme.RoleDone, theme.RoleError:
			t.Errorf("token %v takes role %s", tt, r)
		}
	}
	assert.Equal(t, theme.RoleAdded, of(chroma.GenericInserted).role)
	assert.Equal(t, theme.RoleRemoved, of(chroma.GenericDeleted).role)
}

func TestAnErrorTokenIsPlainText(t *testing.T) {
	assert.Equal(t, theme.RoleText, of(chroma.Error).role)
}
