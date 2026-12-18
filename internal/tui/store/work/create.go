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

// creating is the key of a create in flight in the store's flying set; it is no item ID.
const creating = ""

// Create creates the item. It is in flight until the server answers; then the list is read again. While one is
// in flight, Create does nothing.
func (s Store) Create(req api.NewWorkRequest) (Store, tea.Cmd) {
	s, ok := s.start(creating)
	if !ok {
		return s, nil
	}
	c := s.client
	return s, func() tea.Msg {
		id, err := c.New(context.Background(), req)
		return Created{ID: id, Err: err}
	}
}
