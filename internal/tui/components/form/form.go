// Package form is an inline form: one or more fields, focus moving between them, and the keys that send or
// close it. A page holds a *Model while the form is open, sends it every message and reads the result from the
// Submitted or Cancelled message that Update returns as a command.
package form

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
)

// Submitted is the message of a form that was sent: the value of each field by its name.
type Submitted struct {
	Tag    any
	Values map[string]string
}

// Cancelled is the message of a form that was closed with esc, or with b on a narrow layout while its field is empty.
type Cancelled struct{ Tag any }

// Model is the form.
type Model struct {
	tag    any
	fields []field.Field
	focus  int
	state  State
	values map[string]string
	send   string // the wording of the send key, "send" when empty
	close  string // the wording of the esc key, "cancel" when empty
	width  int    // the columns the form was sized to; 0 when not known
	height int    // the lines the form may fill; 0 when not known, and then its fields take what they want
}

// State is where a form is: still being edited, sent, or cancelled.
type State int

const (
	Editing State = iota
	Sent
	Closed
)

// New is a form of the fields, the first one focused. Tag comes back in Submitted and Cancelled, so a page can
// host several forms.
func New(tag any, fields ...field.Field) *Model {
	fields[0].Focus()
	reg := &field.Register{}
	for _, f := range fields {
		f.Share(reg)
	}
	return &Model{tag: tag, fields: fields}
}

// WithLabels sets the wording of the send and cancel keys in the form's key help; an empty one keeps the
// generic wording. It returns the form so a caller can build and label it in one expression.
func (m *Model) WithLabels(send, cancel string) *Model {
	m.send, m.close = send, cancel
	return m
}

// Update takes every message, not only keys, so a paste reaches the focused field. A tea.WindowSizeMsg sizes
// the fields. Tab and shift+tab move the focus; the send key sends the values if every field accepts its own;
// esc cancels. The command it returns carries the result, or is what the field wants run.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	cmd := m.update(msg)
	m.layout()
	return cmd
}

// layout shares the height among the fields that grow. Each keeps its floor; what is left after every field is
// drawn at its floor goes to the focused one first, up to what its text takes, then to the others in order.
func (m *Model) layout() {
	if m.height == 0 {
		return
	}
	for _, f := range m.fields {
		_, floor := f.Rows()
		f.SetRows(floor)
	}
	free := m.height - strings.Count(m.View(), "\n") - 1
	order := append([]field.Field{m.fields[m.focus]}, m.fields[:m.focus]...)
	order = append(order, m.fields[m.focus+1:]...)
	for _, f := range order {
		want, floor := f.Rows()
		grant := max(min(want-floor, free), 0)
		f.SetRows(floor + grant)
		free -= grant
	}
}

func (m *Model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		for _, f := range m.fields {
			f.SetWidth(msg.Width)
		}
		return nil
	case tea.KeyPressMsg:
		f := m.fields[m.focus]
		switch {
		case key.Matches(msg, next):
			m.move(1, false)
			return nil
		case key.Matches(msg, prev):
			m.move(-1, false)
			return nil
		case key.Matches(msg, m.sendKey()):
			return m.submit()
		case m.backCancels() && key.Matches(msg, back):
			m.state = Closed
			return func() tea.Msg { return Cancelled{m.tag} }
		case !f.Normal():
			// In insert mode every other key, esc included, is the field's.
		case key.Matches(msg, cancel):
			m.state = Closed
			return func() tea.Msg { return Cancelled{m.tag} }
		case key.Matches(msg, down), key.Matches(msg, up):
			m.move(btoi(key.Matches(msg, down))-btoi(key.Matches(msg, up)), true)
			return nil
		case f.AtEdge(true) && key.Matches(msg, lineDown):
			m.move(1, true)
			return nil
		case f.AtEdge(false) && key.Matches(msg, lineUp):
			m.move(-1, true)
			return nil
		}
	}
	return m.fields[m.focus].Update(msg)
}

// backCancels is whether b cancels: in a form of one field, on a narrow layout, which has no esc key, while the
// field is empty. So a reason there cannot start with b. A form of several fields never takes b, so a title
// that starts with b stays typable and a b in an empty second field does not drop the first.
func (m *Model) backCancels() bool {
	return len(m.fields) == 1 && m.width > 0 && layout.Narrow(m.width) && m.fields[m.focus].Value() == ""
}

// move focuses the field by places on. With carry the field takes the mode of the one left, so j and k keep
// the person in normal mode; tab leaves each field in its own mode.
func (m *Model) move(by int, carry bool) {
	old := m.fields[m.focus]
	old.Blur()
	m.focus = (m.focus + by + len(m.fields)) % len(m.fields)
	m.fields[m.focus].Focus()
	if carry {
		m.fields[m.focus].SetNormal(old.Normal())
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// submit checks every field so each shows its own reason, focuses the first that refuses, and sends the values
// if none did.
func (m *Model) submit() tea.Cmd {
	refused := -1
	for i, f := range m.fields {
		if !f.Check() && refused < 0 {
			refused = i
		}
	}
	if refused >= 0 {
		m.fields[m.focus].Blur()
		m.focus = refused
		m.fields[m.focus].Focus()
		return nil
	}
	m.values = make(map[string]string, len(m.fields))
	for _, f := range m.fields {
		m.values[f.Name()] = f.Value()
	}
	m.state = Sent
	values := m.values
	return func() tea.Msg { return Submitted{m.tag, values} }
}

// Focused is whether the form takes the keys: true from New until it sends or cancels, and false on a nil
// form, so a page can ask it without checking whether one is open.
func (m *Model) Focused() bool { return m != nil && m.state == Editing }

// State is where the form is after the last Update. Sent and Closed are final; a caller that reads the outcome
// here need not run the command Update returned.
func (m *Model) State() State { return m.state }

// Values are the values of each field by name, once the form is Sent; nil before.
func (m *Model) Values() map[string]string { return m.values }

// View is the fields one under the other, a blank line between.
func (m *Model) View() string {
	views := make([]string, len(m.fields))
	for i, f := range m.fields {
		views[i] = f.View()
	}
	return strings.Join(views, "\n\n")
}

var (
	cancel   = keymap.Bind("esc", "cancel", "esc")
	back     = keymap.Bind("b", "cancel", "b")
	down     = keymap.Bind("ctrl+j", "next field", "ctrl+j")
	up       = keymap.Bind("ctrl+k", "previous field", "ctrl+k")
	lineDown = keymap.Bind("j", "next field", "j")
	lineUp   = keymap.Bind("k", "previous field", "k")
	next     = keymap.Bind("tab", "next field", "tab")
	prev     = keymap.Bind("shift+tab", "previous field", "shift+tab")
)

// label is the form's own wording, or the generic one when it has none.
func label(own, generic string) string {
	if own != "" {
		return own
	}
	return generic
}

// sendKey is enter in every field, multi-line ones included; ctrl+s also sends.
func (m *Model) sendKey() key.Binding {
	return keymap.Bind("enter", label(m.send, "send"), "enter", "ctrl+s")
}

// Keys are the keys of the form, for the key bar.
func (m *Model) Keys() keymap.KeyMap {
	short := []key.Binding{m.sendKey()}
	if m.fields[m.focus].Multiline() {
		short = append(short, keymap.Bind("shift+enter", "newline", "shift+enter", "alt+enter"))
	}
	if len(m.fields) > 1 {
		short = append(short, next)
	}
	if m.fields[m.focus].Normal() {
		short = append(short, keymap.Bind("esc", label(m.close, "cancel"), "esc"))
	} else {
		short = append(short, keymap.Bind("esc", "normal mode", "esc"))
	}
	if m.backCancels() {
		short = append(short, keymap.Bind("b", label(m.close, "cancel"), "b"))
	}
	return keymap.PageKeys{Short: short, Full: [][]key.Binding{short}}
}
