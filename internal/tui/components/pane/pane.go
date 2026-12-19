// Package pane is the optional left pane: the open goals, marked when they need you, and the agents with a glyph
// for their state. It reads the work store and the agents store it is given and holds only its size, the spinner and
// which section the list starts at.
package pane

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Width is the width of the pane in cells.
const Width = 38

const spinEvery = 120 * time.Millisecond

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Section is a part of the pane's list.
type Section int

// The sections, in the order the pane lists them.
const (
	Goals Section = iota
	Agents
)

// Ticked turns the spinner one step; Gen is the run of the spinner it belongs to.
type Ticked struct{ Gen int }

// Model is the pane: send it the size, then ask for the View of the stores.
type Model struct {
	width, height int
	start         Section
	spin, gen     int
	live          bool
	focus         bool
	sel           string
}

// Keys are the keys of a focused pane: Down and Up move the cursor over the agents, Open opens the agent under it
// when it is blocked, Blur gives the keys back to the page.
type Keys struct{ Down, Up, Open, Blur key.Binding }

// DefaultKeys are the keys of a focused pane.
func DefaultKeys() Keys {
	return Keys{
		Down: keymap.Bind("j", "down", "j", "down"),
		Up:   keymap.Bind("k", "up", "k", "up"),
		Open: keymap.Bind("enter", "open", "enter"),
		Blur: keymap.Bind("esc", "back", "esc"),
	}
}

// Focus gives the pane the cursor over the agents, and Blur takes it away. Focused reports which.
func (m Model) Focus() Model { m.focus = true; return m }

// Blur takes the cursor away.
func (m Model) Blur() Model { m.focus = false; return m }

// Focused reports whether the pane has the cursor.
func (m Model) Focused() bool { return m.focus }

func (m Model) cursor(a agents.Store) int {
	for i, ag := range a.Items() {
		if ag.Workspace+"."+ag.Name == m.sel {
			return i
		}
	}
	return 0
}

// Selected is the agent under the cursor; ok is false when there are none.
func (m Model) Selected(a agents.Store) (agents.Agent, bool) {
	items := a.Items()
	if len(items) == 0 {
		return agents.Agent{}, false
	}
	return items[m.cursor(a)], true
}

// Press moves the cursor on Down and Up, and on Open sends common.OpenMsg for the agent under it when it is
// blocked. handled is false for any other key, and for every key while the pane has no focus.
func (m Model) Press(msg tea.KeyPressMsg, k Keys, a agents.Store) (_ Model, _ tea.Cmd, handled bool) {
	if !m.focus {
		return m, nil, false
	}
	items := a.Items()
	i := m.cursor(a)
	switch {
	case key.Matches(msg, k.Down) && len(items) > 0:
		i = min(i+1, len(items)-1)
	case key.Matches(msg, k.Up) && len(items) > 0:
		i = max(i-1, 0)
	case key.Matches(msg, k.Open):
		ag, ok := m.Selected(a)
		if !ok || ag.State != "blocked" {
			return m, nil, true
		}
		return m, func() tea.Msg { return common.OpenMsg{Route: "agent", ID: ag.Workspace + "." + ag.Name} }, true
	case key.Matches(msg, k.Blur):
		return m.Blur(), nil, true
	default:
		return m, nil, false
	}
	if len(items) > 0 {
		m.sel = items[i].Workspace + "." + items[i].Name
	}
	return m, nil, true
}

// KeyMap is the key bar of a focused pane: Open is listed only while the agent under the cursor is blocked.
func (m Model) KeyMap(k Keys, a agents.Store) keymap.KeyMap {
	short := []key.Binding{k.Down, k.Up}
	if ag, ok := m.Selected(a); ok && ag.State == "blocked" {
		short = append(short, k.Open)
	}
	short = append(short, k.Blur)
	return keymap.PageKeys{Short: short, Full: [][]key.Binding{short}}
}

// Start turns the spinner until Stop. Starting again ends the earlier run.
func (m Model) Start() (Model, tea.Cmd) {
	m.live = true
	m.gen++
	return m, m.tick()
}

// Stop stops the spinner.
func (m Model) Stop() Model {
	m.live = false
	return m
}

func (m Model) tick() tea.Cmd {
	gen := m.gen
	return tea.Tick(spinEvery, func(time.Time) tea.Msg { return Ticked{Gen: gen} })
}

// Update takes the size from a tea.WindowSizeMsg and turns the spinner on a Ticked.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case Ticked:
		if m.live && msg.Gen == m.gen {
			m.spin++
			return m, m.tick()
		}
	}
	return m, nil
}

// Jump makes the list start at a section, so it is the first thing in the pane.
func (m Model) Jump(s Section) Model {
	m.start = s
	return m
}

// View draws the open goals and then the agents, from the section the list starts at, in exactly the last size it
// was given: the lines end in a faint divider.
func (m Model) View(t *theme.Theme, w work.Store, a agents.Store) string {
	needs := map[string]bool{}
	for _, it := range work.AwaitingMyApproval(w) {
		needs[it.Parent] = true
	}
	muted := t.Fg(theme.RoleTextMuted)
	goalHead, goalRows := []string{muted.Render("Goals"), ""}, []string(nil)
	first := true
	for _, it := range w.Items() {
		if it.Type != "goal" || it.Status == "closed" {
			continue
		}
		bar, title := " ", t.Fg(theme.RoleTextSecondary)
		switch {
		case first:
			bar, title = t.Fg(theme.RoleBrand).Render("▍"), t.Bold(theme.RoleTextStrong)
		case it.Status == "paused":
			title = t.Fg(theme.RoleTextFaint)
		}
		first = false
		mark := ""
		if needs[it.ID] || it.TasksClosed {
			mark = status.Needs.Glyph(t)
		}
		goalRows = append(goalRows, layout.Spread(bar+" "+title.Render(it.Title), mark, m.width-3))
	}
	if first {
		goalHead = append(goalHead, muted.Render("  none open"))
	}
	agentHead, agentRows := []string{"", "", muted.Render("Agents"), ""}, []string(nil)
	if err := a.Fetch().Err(); err != nil {
		agentHead = append(agentHead, t.Fg(theme.RoleError).Render("  could not read agents"))
	}
	at := m.cursor(a)
	for i, ag := range a.Items() {
		name := strings.TrimPrefix(ag.Workspace, "ws-") + "." + ag.Name
		bar, title := " ", t.Fg(theme.RoleTextSecondary)
		if m.focus && i == at {
			bar, title = t.Fg(theme.RoleBrand).Render("▍"), t.Bold(theme.RoleTextStrong)
		}
		agentRows = append(agentRows, bar+" "+m.glyph(t, ag.State)+" "+title.Render(name))
	}
	if len(a.Items()) == 0 && a.Fetch().Err() == nil {
		text := "  none"
		if a.Fetch().At().IsZero() {
			text = "  loading"
		}
		agentHead = append(agentHead, muted.Render(text))
	}
	var lines []string
	switch {
	case m.start == Agents:
		lines = clip(muted, agentHead[2:], agentRows, at, m.height)
	case len(goalHead)+len(goalRows)+len(agentHead)+len(agentRows) <= m.height:
		lines = append(append(append(goalHead, goalRows...), agentHead...), agentRows...)
	default:
		need := len(agentHead) + len(agentRows)
		share := m.height * need / (need + len(goalHead) + len(goalRows))
		share = min(max(share, min(need, len(agentHead)+2)), m.height)
		lines = append(clip(muted, goalHead, goalRows, 0, m.height-share), clip(muted, agentHead, agentRows, at, share)...)
	}
	for len(lines) < m.height {
		lines = append(lines, "")
	}
	divider := t.Fg(theme.RoleTextFaint).Render("│") + " "
	for i := range lines[:m.height] {
		lines[i] = pad(layout.Fit(lines[i], m.width-2), m.width-2) + divider
	}
	return strings.Join(lines[:m.height], "\n")
}

func clip(muted lipgloss.Style, head, rows []string, at, n int) []string {
	if n <= 0 {
		return nil
	}
	room := n - len(head)
	if room <= 0 {
		return head[:n]
	}
	if len(rows) <= room {
		return append(head, rows...)
	}
	shown := room - 1
	from := min(max(at-shown+1, 0), len(rows)-shown)
	out := append(head, rows[from:from+shown]...)
	return append(out, muted.Render(fmt.Sprintf("  +%d more", len(rows)-shown)))
}

func pad(s string, w int) string { return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0)) }

func (m Model) glyph(t *theme.Theme, state string) string {
	switch state {
	case "working":
		return t.Fg(theme.RoleWorking).Render(spinner[m.spin%len(spinner)])
	case "blocked":
		return status.Blocked.Glyph(t)
	}
	return t.Fg(theme.RoleTextFaint).Render("·")
}
