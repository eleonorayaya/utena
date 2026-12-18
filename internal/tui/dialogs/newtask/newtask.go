// Package newtask is the dialog that creates a task in a goal: a form of title (required), description and
// acceptance (optional) whose values become a work.CreateMsg with the goal as parent.
package newtask

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/dialog"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// New is the dialog for a new task in the goal with this ID, drawn with t.
func New(t *theme.Theme, goal string) common.Overlay {
	f := form.New("new task",
		field.NewInput(t, field.Options{Name: "title", Label: "Title", Validate: func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("the title is empty")
			}
			return nil
		}}),
		field.NewArea(t, field.Options{Name: "description", Label: "Description"}),
		field.NewArea(t, field.Options{Name: "acceptance", Label: "Acceptance"}),
	).WithLabels("Create", "Cancel")
	return dialog.New("New task", f, func(v map[string]string) tea.Msg {
		return work.CreateMsg{Req: api.NewWorkRequest{
			Title:       strings.TrimSpace(v["title"]),
			Parent:      goal,
			Description: v["description"],
			Acceptance:  v["acceptance"],
		}}
	})
}
