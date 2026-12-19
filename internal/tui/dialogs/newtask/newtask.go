// Package newtask is the dialog that creates a task in a goal: a form of title (required), description and
// acceptance (optional), and the goal's open tasks to be blocked by (zero or more), whose values become a
// work.CreateMsg with the goal as parent.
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

// New is the dialog for a new task in the goal with this ID, drawn with t. open are the goal's open tasks, which
// the new task can wait for; with none, the dialog has no such field.
func New(t *theme.Theme, goal string, open []api.WorkItem) common.Overlay {
	fields := []field.Field{
		field.NewInput(t, field.Options{Name: "title", Label: "Title", Validate: func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("the title is empty")
			}
			return nil
		}}),
	}
	if len(open) > 0 {
		picks := make([]field.Pick, len(open))
		for i, it := range open {
			picks[i] = field.Pick{ID: it.ID, Label: it.Title}
		}
		fields = append(fields, field.NewPicks(t, field.Options{Name: "after", Label: "Blocked by"}, picks))
	}
	fields = append(fields,
		field.NewArea(t, field.Options{Name: "description", Label: "Description"}),
		field.NewArea(t, field.Options{Name: "acceptance", Label: "Acceptance"}),
	)
	f := form.New("new task", fields...).WithLabels("Create", "Cancel")
	return dialog.New("New task", f, func(v map[string]string) tea.Msg {
		return work.CreateMsg{Req: api.NewWorkRequest{
			Title:       strings.TrimSpace(v["title"]),
			Parent:      goal,
			After:       after(v["after"]),
			Description: v["description"],
			Acceptance:  v["acceptance"],
		}}
	})
}

// after is the IDs in a Picks value.
func after(v string) []string {
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}
