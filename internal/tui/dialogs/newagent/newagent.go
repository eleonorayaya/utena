// Package newagent is the dialog that starts work on a goal: a form of host, workspace, agent kind, agent name
// and prompt whose values become a Msg. The store that acts on the Msg creates the workspace and the agent,
// assigns the goal to the agent and sends it the prompt as it starts.
package newagent

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/dialog"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// DefaultKind and DefaultName are what the form starts with: a Claude Code agent named for the lead of a goal.
const (
	DefaultKind = "claude"
	DefaultName = "lead"
)

// Msg asks the frame to create the workspace, start the agent in it, assign Goal to it and send it Prompt.
type Msg struct {
	Goal, Host, Workspace, Kind, Name, Prompt string
}

// New is the dialog for a goal, drawn with t. host is the configured default host; the workspace starts as the
// goal's ID. Every field can be edited.
func New(t *theme.Theme, goal, host string) common.Overlay {
	required := func(what string) func(string) error {
		return func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("the " + what + " is empty")
			}
			return nil
		}
	}
	f := form.New("new agent",
		field.NewInput(t, field.Options{Name: "host", Label: "Host", Initial: host, Validate: required("host")}),
		field.NewInput(t, field.Options{Name: "workspace", Label: "Workspace", Initial: goal, Validate: required("workspace")}),
		field.NewInput(t, field.Options{Name: "kind", Label: "Kind (claude or opencode)", Initial: DefaultKind, Validate: func(s string) error {
			if s != "claude" && s != "opencode" {
				return errors.New("the kind is claude or opencode")
			}
			return nil
		}}),
		field.NewInput(t, field.Options{Name: "name", Label: "Agent name", Initial: DefaultName, Validate: required("name")}),
		field.NewArea(t, field.Options{Name: "prompt", Label: "Prompt"}),
	)
	return dialog.New("New agent", f, func(v map[string]string) tea.Msg {
		return Msg{
			Goal:      goal,
			Host:      strings.TrimSpace(v["host"]),
			Workspace: strings.TrimSpace(v["workspace"]),
			Kind:      v["kind"],
			Name:      strings.TrimSpace(v["name"]),
			Prompt:    v["prompt"],
		}
	})
}
