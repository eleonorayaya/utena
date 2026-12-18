package work

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
)

// CreateMsg asks the frame to create an item through the store. Approver left empty is the caller, as in the CLI.
type CreateMsg struct{ Req api.NewWorkRequest }

// Created answers Create: the new item's ID, or why the server refused, which the frame hands to the toasts
// store. The frame passes a success on to the page, which selects the item once the list is read again.
type Created struct {
	ID  string
	Err error
}

// Create creates the item. It is in flight until the server answers; then the list is read again. While one is
// in flight, Create does nothing.
func (s Store) Create(req api.NewWorkRequest) (Store, tea.Cmd) {
	if s.creating || s.client == nil {
		return s, nil
	}
	s.creating = true
	c := s.client
	return s, func() tea.Msg {
		id, err := c.New(context.Background(), req)
		return Created{ID: id, Err: err}
	}
}
