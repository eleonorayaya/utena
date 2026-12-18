package work

import (
	"context"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
)

// CreateMsg asks the frame to confirm creating an item, then create it. A page sends it when its form is
// submitted; Approver left empty is the caller, as in the CLI.
type CreateMsg struct{ Req api.NewWorkRequest }

// CreateConfirmedMsg is the yes of the confirm: the frame creates the item through the store.
type CreateConfirmedMsg struct{ Req api.NewWorkRequest }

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
	if s.flying[creating] || s.client == nil {
		return s, nil
	}
	s = s.fly(creating, true)
	c := s.client
	return s, func() tea.Msg {
		id, err := c.New(context.Background(), req)
		return Created{ID: id, Err: err}
	}
}

var plain = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func quote(s string) string {
	if plain.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Command is the `utena work new` command that does what req asks, for the confirm to show.
func Command(req api.NewWorkRequest) string {
	args := []string{"utena", "work", "new", quote(req.Title)}
	flag := func(name, v string) {
		if v != "" {
			args = append(args, name, quote(v))
		}
	}
	flag("--project", req.Project)
	flag("--parent", req.Parent)
	for _, a := range req.After {
		flag("--after", a)
	}
	for _, t := range req.Tags {
		flag("--tag", t)
	}
	flag("--approver", req.Approver)
	for _, l := range req.Links {
		flag("--link", l)
	}
	flag("--description", req.Description)
	flag("--acceptance", req.Acceptance)
	return strings.Join(args, " ")
}
