package common_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

// typing is a page that takes text: it satisfies Page and Capturer.
type typing struct{ on bool }

func (typing) Title() string                           { return "Compose" }
func (typing) Keys() keymap.KeyMap                     { return keymap.NoKeys }
func (p typing) Update(tea.Msg) (common.Page, tea.Cmd) { return p, nil }
func (p typing) View() string                          { return "text" }
func (p typing) Capturing() bool                       { return p.on }

func TestAPageCanBeAPageAndACapturer(t *testing.T) {
	var p common.Page = typing{on: true}
	c, ok := p.(common.Capturer)
	assert.True(t, ok)
	assert.True(t, c.Capturing())
	assert.Equal(t, "text", p.View())
}

func TestPushAndPopCarryThePage(t *testing.T) {
	var m tea.Msg = common.PushMsg{Page: typing{}}
	assert.Equal(t, "Compose", m.(common.PushMsg).Page.Title())
	m = common.PopMsg{}
	_, ok := m.(common.PopMsg)
	assert.True(t, ok)
}
