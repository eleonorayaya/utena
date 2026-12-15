package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
)

// updateStores offers the message to every store in the context; each applies what is its own and ignores the
// rest.
func updateStores(c *common.Context, msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	c.Work, cmd = c.Work.Update(msg)
	c.Toasts = c.Toasts.Update(msg)
	return cmd
}

// offline reports whether any store's last refresh failed. Each store keeps its own sync status; this is the one
// place that asks them all.
func offline(c *common.Context) bool { return c.Work.State().Offline() }
