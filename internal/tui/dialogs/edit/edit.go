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
	// The textarea rewrites a tab as spaces, so a text is compared with what its field held when built, not
	// with the item's text: an untouched text is never sent.
	var d0, a0 string
	// The server refuses an empty text, so a text that changed must pass api.ValidateBody.
	body := func(what string, initial *string) func(string) error {
		return func(s string) error {
			if s == *initial {
				return nil
			}
			return api.ValidateBody(what, s)
		}
	}
	desc := field.NewArea(t, field.Options{Name: "description", Label: "Description", Initial: item.Description, Validate: body("description", &d0)})
	acc := field.NewArea(t, field.Options{Name: "acceptance", Label: "Acceptance", Initial: item.Acceptance, Validate: body("acceptance", &a0)})
	d0, a0 = desc.Value(), acc.Value()
	title := field.NewInput(t, field.Options{Name: "title", Label: "Title", Initial: item.Title, Validate: func(s string) error {
		switch {
		case strings.TrimSpace(s) == "":
			return errors.New("a title is needed")
		case strings.TrimSpace(s) == item.Title && desc.Value() == d0 && acc.Value() == a0:
			return errors.New("nothing changed")
		}
		return nil
	}})
	return dialog.New(item.Title, form.New("edit", title, desc, acc).WithLabels("Save", "Cancel"), func(v map[string]string) tea.Msg {
		e := work.EditMsg{ID: item.ID}
		if title := strings.TrimSpace(v["title"]); title != item.Title {
			e.Title = &title
		}
		if d := v["description"]; d != d0 {
			e.Description = &d
		}
		if a := v["acceptance"]; a != a0 {
			e.Acceptance = &a
		}
		return e
	})
}
