// Package commentdlg holds the dialogs of a draft comment: write one on lines of a version, change one, and
// confirm removing one. Each sends the message of the comments store that does it.
package commentdlg

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/dialog"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

func text(t *theme.Theme, initial string) field.Field {
	return field.NewArea(t, field.Options{Name: "body", Label: "Comment", Initial: initial, Validate: func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("the comment is empty")
		}
		return nil
	}})
}

func lines(from, to int) string {
	if from == to {
		return fmt.Sprintf("line %d", from)
	}
	return fmt.Sprintf("lines %d-%d", from, to)
}

// New is the dialog that writes a draft on lines from..to of the version.
func New(t *theme.Theme, v comments.Ref, from, to int) common.Overlay {
	return dialog.New("Comment on "+lines(from, to), form.New("comment", text(t, "")).WithLabels("Add", "Cancel"), func(vals map[string]string) tea.Msg {
		return comments.AddMsg{Ref: v, From: from, To: to, Body: strings.TrimSpace(vals["body"])}
	})
}

// Edit is the dialog that changes the text of draft number, which holds body.
func Edit(t *theme.Theme, v comments.Ref, number int, body string) common.Overlay {
	return dialog.New(fmt.Sprintf("Edit draft %d", number), form.New("edit comment", text(t, body)).WithLabels("Save", "Cancel"), func(vals map[string]string) tea.Msg {
		return comments.EditMsg{Ref: v, Number: number, Body: strings.TrimSpace(vals["body"])}
	})
}

const (
	commentOnly = "comment only"
	sendBack    = "send back"
)

// Send is the dialog that sends the drafts on the item as one review: left and right pick whether the item goes
// back or only the comments are sent, and the reason is needed to send it back.
func Send(t *theme.Theme, item string) common.Overlay {
	mode := field.NewChoice(t, field.Options{Name: "mode", Label: "Send"}, []string{commentOnly, sendBack})
	reason := field.NewArea(t, field.Options{Name: "reason", Label: "Reason", Validate: func(s string) error {
		if mode.Value() == sendBack && strings.TrimSpace(s) == "" {
			return errors.New("the reason is empty")
		}
		return nil
	}})
	return dialog.New("Send review on "+item, form.New("review", mode, reason).WithLabels("Send", "Cancel"), func(vals map[string]string) tea.Msg {
		return comments.SendMsg{Item: item, Body: strings.TrimSpace(vals["reason"]), SendBack: vals["mode"] == sendBack}
	})
}

type confirm struct {
	title, text string
	ref         comments.Ref
	number      int
	keys        keymap.PageKeys
}

// Delete is the dialog that asks before draft c is removed, which cannot be undone: it names the draft, the lines
// from..to the person sees it on and its first line; enter deletes and esc cancels.
func Delete(v comments.Ref, c api.Comment, from, to int) common.Overlay {
	first := strings.SplitN(strings.TrimSpace(c.Body), "\n", 2)[0]
	del, cancel := keymap.Bind("enter", "delete", "enter"), keymap.Bind("esc", "cancel", "esc")
	short := []key.Binding{del, cancel}
	return confirm{
		title:  fmt.Sprintf("Delete draft %d", c.Number),
		text:   fmt.Sprintf("Draft %d on %s will be deleted:\n%s", c.Number, lines(from, to), first),
		ref:    v,
		number: c.Number,
		keys:   keymap.PageKeys{Short: short, Full: [][]key.Binding{short}},
	}
}

func (m confirm) Keys() keymap.KeyMap { return m.keys }

func (m confirm) Update(msg tea.Msg) (common.Overlay, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch {
	case key.Matches(k, m.keys.Short[0]):
		return m, tea.Batch(common.CloseOverlay, func() tea.Msg { return comments.DeleteMsg{Ref: m.ref, Number: m.number} })
	case key.Matches(k, m.keys.Short[1]):
		return m, common.CloseOverlay
	}
	return m, nil
}

func (m confirm) View(t *theme.Theme) string {
	return t.Bold(theme.RoleTextStrong).Render(m.title) + "\n\n" + m.text
}
