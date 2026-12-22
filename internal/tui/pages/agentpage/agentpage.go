// Package agentpage is the page of one agent: its last output, and for a blocked agent the question in bold with
// the numbered answers its dialog offers, and m for a free message. The answers are read from the agent's screen.
package agentpage

import (
	"errors"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page shows one agent, found in the store by its workspace and name. It reads the agents store and holds only
// the size and the free message form while it is open.
type Page struct {
	keys          keys
	agents        *agents.Store
	theme         *theme.Theme
	ws, name      string
	width, height int
	form          *form.Model
}

// New is the page of the agent called name in workspace ws; it reads a and draws with t.
func New(ws, name string, a *agents.Store, t *theme.Theme) *Page {
	return &Page{keys: defaultKeys(), ws: ws, name: name, agents: a, theme: t}
}

// Route is the ID the frame opens the page with: the workspace and the agent's name.
func Route(a agents.Agent) string { return a.Workspace + "." + a.Name }

// FromRoute is New for the ID of Route.
func FromRoute(id string, a *agents.Store, t *theme.Theme) *Page {
	ws, name, _ := strings.Cut(id, ".")
	return New(ws, name, a, t)
}

func (p *Page) Title() string { return p.ws + "." + p.name }

func (p *Page) agent() (agents.Agent, bool) { return p.agents.Find(p.ws, p.name) }

// Init asks for the agent's screen.
func (p *Page) Init() tea.Cmd {
	a, ok := p.agent()
	if !ok {
		return nil
	}
	return func() tea.Msg { return agents.ReadMsg{Agent: a} }
}

func (p *Page) Focused() bool { return p.form.Focused() }

// answerable are the numbered answers of the screen while the agent is blocked.
func (p *Page) answerable() []Option {
	a, ok := p.agent()
	if !ok || a.State != "blocked" || p.agents.Sending(a) {
		return nil
	}
	opts, _ := Options(p.agents.ScreenOf(a).Text)
	return opts
}

func (p *Page) canMessage() bool {
	a, ok := p.agent()
	return ok && a.State == "blocked" && !p.agents.Sending(a)
}

func (p *Page) Keys() keymap.KeyMap {
	if p.form != nil {
		return p.form.Keys()
	}
	var k []key.Binding
	if len(p.answerable()) > 0 {
		k = append(k, p.keys.Answer)
	}
	if p.canMessage() {
		k = append(k, p.keys.Message)
	}
	k = append(k, p.keys.Back)
	return keymap.PageKeys{Short: k, Full: [][]key.Binding{k}}
}

func (p *Page) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		if p.form != nil {
			return p, p.form.Update(msg)
		}
		return p, nil
	case form.Submitted:
		p.form = nil
		return p, p.answer(strings.TrimSpace(msg.Values["message"]) + "\n")
	case form.Cancelled:
		p.form = nil
		return p, nil
	}
	if p.form != nil {
		return p, p.form.Update(msg)
	}
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(k, p.keys.Back):
			return p, func() tea.Msg { return common.PopMsg{} }
		case key.Matches(k, p.keys.Message):
			if p.canMessage() {
				p.form = form.New(nil, field.NewInput(p.theme, field.Options{Name: "message", Label: "Message", Validate: func(s string) error {
					if strings.TrimSpace(s) == "" {
						return errors.New("the message is empty")
					}
					return nil
				}}))
				return p, p.form.Update(tea.WindowSizeMsg{Width: p.width})
			}
		default:
			for _, o := range p.answerable() {
				if k.String() == o.Number {
					return p, p.answer(o.Number)
				}
			}
		}
	}
	return p, nil
}

func (p *Page) answer(text string) tea.Cmd {
	a, ok := p.agent()
	if !ok {
		return nil
	}
	return func() tea.Msg { return agents.AnswerMsg{Agent: a, Text: text} }
}

func (p *Page) View() string {
	t := p.theme
	muted := t.Fg(theme.RoleTextMuted)
	a, ok := p.agent()
	if !ok {
		return muted.Render("This agent is not running.")
	}
	head := layout.Spread(t.Bold(theme.RoleTextStrong).Render(p.Title()), p.state(a), p.width)
	screen := p.agents.ScreenOf(a)
	opts, output := Options(screen.Text)
	var tail []string
	switch {
	case a.State != "blocked":
		output = ansi.Strip(screen.Text)
	case p.agents.Sending(a):
		tail = []string{"", muted.Render("Sending…")}
	default:
		if a.Question != "" {
			tail = append(tail, "")
			for i, l := range strings.Split(ansi.Wrap(a.Question, max(p.width-3, 1), ""), "\n") {
				lead := "   "
				if i == 0 {
					lead = t.Fg(theme.RoleBlocked).Render("!") + "  "
				}
				tail = append(tail, lead+t.Bold(theme.RoleTextStrong).Render(l))
			}
		}
		tail = append(tail, "")
		for _, o := range opts {
			for i, l := range strings.Split(ansi.Wrap(o.Label, max(p.width-6, 1), ""), "\n") {
				lead := "      "
				if i == 0 {
					lead = "   " + t.Bold(theme.RoleTextStrong).Render(o.Number) + "  "
				}
				tail = append(tail, lead+t.Fg(theme.RoleTextSecondary).Render(l))
			}
		}
		if len(opts) > 0 {
			tail = append(tail, "")
		}
		if p.form != nil {
			tail = append(tail, p.form.View())
		} else {
			tail = append(tail, "   "+t.Bold(theme.RoleTextStrong).Render("m")+"  "+t.Fg(theme.RoleTextSecondary).Render("Message"))
		}
	}
	lines := []string{head, ""}
	switch {
	case screen.Err != nil:
		lines = append(lines, t.Fg(theme.RoleError).Render("Could not read the screen: "+screen.Err.Error()))
	case !screen.Read:
		lines = append(lines, muted.Render("Reading the screen…"))
	default:
		room := max(p.height-len(lines)-len(tail), 0)
		for _, l := range lastLines(output, room) {
			lines = append(lines, muted.Render(layout.Fit(l, p.width)))
		}
	}
	return strings.Join(append(lines, tail...), "\n")
}

func (p *Page) state(a agents.Agent) string {
	t := p.theme
	switch a.State {
	case "blocked":
		return t.Fg(theme.RoleBlocked).Render("! blocked")
	case "working":
		return t.Fg(theme.RoleWorking).Render("working")
	}
	return t.Fg(theme.RoleTextMuted).Render(a.State)
}

func lastLines(s string, n int) []string {
	lines := strings.Split(strings.TrimRight(s, " \n"), "\n")
	return lines[max(len(lines)-n, 0):]
}
