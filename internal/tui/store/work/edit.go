package work

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// EditMsg asks the frame to edit an item through the store. Only the fields that are set change, as in
// utena work edit.
type EditMsg struct {
	ID                             string
	Title, Description, Acceptance *string
}

// Edited answers Edit: nil, or why the server refused, which the frame hands to the toasts store.
type Edited struct {
	ID  string
	Err error
}

// Edit changes the item. It is in flight until the server answers; then the list is read again. While an
// action on the item is in flight, Edit does nothing.
func (s Store) Edit(e EditMsg) (Store, tea.Cmd) {
	s, ok := s.start(e.ID)
	if !ok {
		return s, nil
	}
	c := s.client
	return s, func() tea.Msg { return Edited{ID: e.ID, Err: c.Edit(context.Background(), e)} }
}
