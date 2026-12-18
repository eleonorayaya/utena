// Package edit is the dialog that edits an item: a form of its title (required), description and acceptance,
// starting on their current values, whose changed values become a work.EditMsg.
package edit

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/dialog"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// New is the dialog for editing the item, drawn with t. The form refuses an empty title and an edit that
// changes nothing; the message it sends has only the fields that changed.
func New(t *theme.Theme, item api.WorkItem) dialog.Model {
	// The server refuses an empty text, so a text that changed must pass api.ValidateBody.
	body := func(what, initial string) func(string) error {
		return func(s string) error {
			if s == initial {
				return nil
			}
			return api.ValidateBody(what, s)
		}
	}
	desc := field.NewArea(t, field.Options{Name: "description", Label: "Description", Initial: item.Description, Validate: body("description", item.Description)})
	acc := field.NewArea(t, field.Options{Name: "acceptance", Label: "Acceptance", Initial: item.Acceptance, Validate: body("acceptance", item.Acceptance)})
	title := field.NewInput(t, field.Options{Name: "title", Label: "Title", Initial: item.Title, Validate: func(s string) error {
		switch {
		case strings.TrimSpace(s) == "":
			return errors.New("a title is needed")
		case strings.TrimSpace(s) == item.Title && desc.Value() == item.Description && acc.Value() == item.Acceptance:
			return errors.New("nothing changed")
		}
		return nil
	}})
	return dialog.New("Edit "+item.ID, form.New("edit", title, desc, acc), func(v map[string]string) tea.Msg {
		e := work.EditMsg{ID: item.ID}
		if title := strings.TrimSpace(v["title"]); title != item.Title {
			e.Title = &title
		}
		if d := v["description"]; d != item.Description {
			e.Description = &d
		}
		if a := v["acceptance"]; a != item.Acceptance {
			e.Acceptance = &a
		}
		return e
	})
}
