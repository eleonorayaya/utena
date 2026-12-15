package keymap

import (
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestBindMatchesAnyOfItsKeysAndListsOneHelpKey(t *testing.T) {
	b := Bind("?", "close", "?", "esc")
	assert.True(t, key.Matches(tea.KeyPressMsg{Code: '?', Text: "?"}, b))
	assert.True(t, key.Matches(tea.KeyPressMsg{Code: tea.KeyEscape}, b))
	assert.False(t, key.Matches(tea.KeyPressMsg{Code: 'x', Text: "x"}, b))
	assert.Equal(t, key.Help{Key: "?", Desc: "close"}, b.Help())
}

func TestPageKeysAndNoKeys(t *testing.T) {
	a := Bind("n", "next", "n")
	k := PageKeys{Short: []key.Binding{a}, Full: [][]key.Binding{{a}}}
	assert.Len(t, k.ShortHelp(), 1)
	assert.Len(t, k.FullHelp(), 1)
	assert.Empty(t, NoKeys.ShortHelp())
	assert.Empty(t, NoKeys.FullHelp())
}

func TestADisabledBindingIsNotEnabled(t *testing.T) {
	a := Bind("n", "next", "n")
	a.SetEnabled(false)
	assert.False(t, a.Enabled())
}
