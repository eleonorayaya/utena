// Package newgoal is the dialog that makes a goal: a title, an optional description and acceptance, and the
// project. Submitting it asks the frame to create the goal.
package newgoal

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

// New is the dialog. The project is a choice among the project names, starting on project; a goal needs one, so
// with none given the dialog refuses to send and says what to do.
func New(t *theme.Theme, projects []string, project string) dialog.Model {
	title := func(v string) error {
		if strings.TrimSpace(v) == "" {
			return errors.New("a title is needed")
		}
		return nil
	}
	fields := []field.Field{
		field.NewInput(t, field.Options{Name: "title", Label: "Title", Validate: title}),
		field.NewArea(t, field.Options{Name: "description", Label: "Description"}),
		field.NewArea(t, field.Options{Name: "acceptance", Label: "Acceptance"}),
	}
	needed := func(v string) error {
		if v == "" {
			return errors.New("no projects: run utena project new")
		}
		return nil
	}
	fields = append(fields, field.NewChoice(t, field.Options{Name: "project", Label: "Project", Initial: project, Validate: needed}, projects))
	return dialog.New("New goal", form.New("new goal", fields...).WithLabels("Create", "Cancel"), func(v map[string]string) tea.Msg {
		return work.CreateMsg{Req: api.NewWorkRequest{Title: v["title"], Project: v["project"], Description: v["description"], Acceptance: v["acceptance"]}}
	})
}
