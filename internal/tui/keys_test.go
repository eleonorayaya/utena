package tui

import (
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestGlobalKeysMatchTheirKeys(t *testing.T) {
	g := DefaultGlobalKeys()
	for _, c := range []struct {
		msg tea.KeyPressMsg
		b   key.Binding
	}{
		{tea.KeyPressMsg{Code: '?', Text: "?"}, g.Help},
		{tea.KeyPressMsg{Code: '?', Text: "?"}, g.HelpClose},
		{tea.KeyPressMsg{Code: tea.KeyEscape}, g.HelpClose},
		{tea.KeyPressMsg{Code: 'q', Text: "q"}, g.Quit},
		{tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, g.ForceQuit},
	} {
		assert.True(t, key.Matches(c.msg, c.b), "%v", c.msg)
	}
	assert.False(t, key.Matches(tea.KeyPressMsg{Code: 'x', Text: "x"}, g.Help, g.HelpClose, g.Quit, g.ForceQuit))
}
