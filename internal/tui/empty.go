package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
)

// emptyPage is the root page when none is given.
type emptyPage struct{}

func (emptyPage) Title() string                           { return "utena" }
func (emptyPage) Keys() keymap.KeyMap                     { return keymap.NoKeys }
func (p emptyPage) Update(tea.Msg) (common.Page, tea.Cmd) { return p, nil }
func (emptyPage) View() string                            { return "" }
func (emptyPage) Focused() bool                           { return false }
func (emptyPage) Init() tea.Cmd                           { return nil }
