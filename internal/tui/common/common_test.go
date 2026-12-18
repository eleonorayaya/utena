package common_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

type typing struct{}

func (typing) Title() string                           { return "Compose" }
func (typing) Keys() keymap.KeyMap                     { return keymap.NoKeys }
func (p typing) Update(tea.Msg) (common.Page, tea.Cmd) { return p, nil }
func (p typing) View() string                          { return "text" }
func (typing) Focused() bool                           { return false }
func (typing) Init() tea.Cmd                           { return nil }

func TestPushAndPopCarryThePage(t *testing.T) {
	var m tea.Msg = common.PushMsg{Page: typing{}}
	assert.Equal(t, "Compose", m.(common.PushMsg).Page.Title())
	m = common.PopMsg{}
	_, ok := m.(common.PopMsg)
	assert.True(t, ok)
}
