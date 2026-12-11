package main

import (
	"slices"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
)

type createMode int

const (
	createOff createMode = iota
	// createProject asks for the project of a new goal that could not be inferred.
	createProject
	createTitle
	createConfirm
	createSending
)

// tuiCreate is the state of making a goal or a task: work new, from the TUI.
type tuiCreate struct {
	mode createMode
	// goal is true for a new goal (in project), false for a task under parent.
	goal        bool
	parent      string
	parentTitle string
	project     string
	title       string
	err         string
	// focus is the id of what was just made: the next list read puts the cursor on it.
	focus string
}

type tuiCreateMsg struct {
	id  string
	err error
}

func (m *tuiModel) creating() bool { return m.create.mode != createOff }

// goalOfRow is the goal a row of Goals belongs to, whether the row is the goal or one of its tasks.
func (m *tuiModel) goalOfRow(id string) (tuiGoal, bool) {
	if g, ok := m.goalByID(id); ok {
		return g, true
	}
	for _, g := range m.data.goals {
		for _, t := range flatTasks(slices.Concat(g.tasks, g.pausedTasks), 0, func(tuiTask) bool { return true }) {
			if t.item.ID == id {
				return g, true
			}
		}
	}
	return tuiGoal{}, false
}

// createGoalHere is the goal the cursor is on or in: the row of Goals, the Goal page, or the goal of Home's row.
func (m *tuiModel) createGoalHere() (tuiGoal, bool) {
	switch m.screen {
	case screenGoals:
		return m.goalOfRow(m.goals.id)
	case screenGoal:
		return m.goalByID(m.goals.id)
	case screenNow:
		if ws := m.visWaits(); m.now.idx >= 0 && m.now.idx < len(ws) {
			return m.goalByID(ws[m.now.idx].goal.ID)
		}
	}
	return tuiGoal{}, false
}

// projectGuess is the project a new goal goes in: the one of the goal under the cursor, else the only
// project the listed goals have. "" when it cannot be told.
func (m *tuiModel) projectGuess() string {
	if g, ok := m.createGoalHere(); ok && len(g.item.Projects) > 0 {
		return g.item.Projects[0]
	}
	var found []string
	for _, g := range m.data.goals {
		for _, p := range g.item.Projects {
			if !slices.Contains(found, p) {
				found = append(found, p)
			}
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

// createStart is t (a task under the goal here; a goal when Goals has no goal to take it) or G (a goal).
func (m *tuiModel) createStart(goal bool) {
	g, ok := m.createGoalHere()
	if !goal && !ok {
		if m.screen == screenGoals {
			goal = true
		} else {
			m.notice = "no goal here: G makes one"
			return
		}
	}
	m.create = tuiCreate{mode: createTitle, goal: goal}
	if !goal {
		m.create.parent, m.create.parentTitle = g.item.ID, g.item.Title
		return
	}
	if m.create.project = m.projectGuess(); m.create.project == "" {
		m.create.mode = createProject
	}
}

func (m *tuiModel) createKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := &m.create
	c.err = ""
	if k.String() == "ctrl+c" {
		return m, tea.Quit
	}
	switch c.mode {
	case createProject, createTitle:
		text := &c.title
		if c.mode == createProject {
			text = &c.project
		}
		switch {
		case key.Matches(k, m.keys.confirm):
			*text = strings.TrimSpace(*text)
			if *text == "" {
				c.err = "Write a line first"
				return m, nil
			}
			if c.mode == createProject {
				if err := api.ValidateProjectName(*text); err != nil {
					c.err = tuiSafeText(err.Error())
					return m, nil
				}
				c.mode = createTitle
				return m, nil
			}
			if err := api.ValidateText("TITLE", *text); err != nil {
				c.err = tuiSafeText(err.Error())
				return m, nil
			}
			c.mode = createConfirm
		case k.String() == "esc":
			if c.mode == createTitle && c.goal && c.project == "" {
				c.mode = createProject
			} else {
				*c = tuiCreate{}
			}
		case k.String() == "backspace":
			_, n := utf8.DecodeLastRuneInString(*text)
			*text = (*text)[:len(*text)-n]
		case k.Text != "":
			*text += noteOneLine(k.Text)
		}
	case createConfirm:
		switch {
		case key.Matches(k, m.keys.yes):
			return m, m.sendCreate()
		case k.String() == "esc":
			c.mode = createTitle
		}
	}
	return m, nil
}

func (m *tuiModel) createPaste(s string) {
	switch m.create.mode {
	case createTitle:
		m.create.title += noteOneLine(s)
	case createProject:
		m.create.project += noteOneLine(s)
	}
}

func (m *tuiModel) sendCreate() tea.Cmd {
	c := &m.create
	c.mode, c.err = createSending, ""
	src, ctx, req := m.src, m.ctx, m.createRequest()
	return func() tea.Msg {
		id, err := src.create(ctx, req)
		return tuiCreateMsg{id: id, err: err}
	}
}

// createRequest is what work new sends: no approver, so the server's default (the caller) applies.
func (m *tuiModel) createRequest() api.NewWorkRequest {
	c := m.create
	if c.goal {
		return api.NewWorkRequest{Title: c.title, Project: c.project}
	}
	return api.NewWorkRequest{Title: c.title, Parent: c.parent}
}

// createCommand is the command that does what the confirm says.
func (m *tuiModel) createCommand() string {
	c := m.create
	if c.goal {
		return "utena work new " + tuiShellQuote(c.title) + " -p " + c.project
	}
	return "utena work new " + tuiShellQuote(c.title) + " --parent " + c.parent
}

func (m *tuiModel) createReply(msg tuiCreateMsg) tea.Cmd {
	c := &m.create
	if c.mode != createSending {
		return nil
	}
	if msg.err != nil {
		c.mode, c.err = createTitle, "Not made: "+tuiSafeText(msg.err.Error())
		return nil
	}
	*c = tuiCreate{focus: msg.id}
	m.filter = ""
	m.notice = "made " + msg.id
	return m.fetchList()
}

// focusCreated puts the cursor on the item just made, once the list that holds it is read.
func (m *tuiModel) focusCreated() {
	id := m.create.focus
	if id == "" {
		return
	}
	m.create.focus = ""
	switch m.screen {
	case screenGoals:
		if g, ok := m.goalOfRow(id); ok {
			m.expanded[g.item.ID] = true
		}
		m.goals.moveTo(slices.Index(m.goalRowIDs(), id), m.goalRowIDs())
	case screenGoal:
		ids := taskIDs(m.visTasks())
		if i := slices.Index(ids, id); i >= 0 {
			m.goalOnNotes = false
			m.tasks.moveTo(i, ids)
		}
	case screenNow:
		ids := waitIDs(m.visWaits())
		if i := slices.Index(ids, id); i >= 0 {
			m.now.moveTo(i, ids)
		}
	}
	m.touch()
}

// createLine is the hints line while the title or the project is typed.
func (m *tuiModel) createLine(p palette) string {
	c := m.create
	what := "new task under " + c.parent + ": "
	body, post := c.title, "▏  ⏎ review  esc cancel"
	if c.goal {
		what = "new goal in " + c.project + ": "
		if c.project == "" {
			what = "new goal: "
		}
	}
	switch c.mode {
	case createProject:
		what, body, post = "new goal, project? ", c.project, "▏  ⏎ next  esc cancel"
	case createSending:
		body, post = "", "making it…"
	}
	if c.err != "" {
		post += "  " + c.err
	}
	pre := " " + p.fg(p.accent).Render("+ "+what)
	if avail := m.w - ansi.StringWidth(pre) - ansi.StringWidth(post) - 1; ansi.StringWidth(body) > avail {
		body = ansi.TruncateLeft(body, ansi.StringWidth(body)-max(avail-1, 0), "…")
	}
	return ansi.Truncate(pre+body+p.fg(p.muted).Render(post), m.w, "")
}

// viewCreateConfirm shows what is about to be made and the command that makes it.
func (m *tuiModel) viewCreateConfirm(p palette, w, bh int) []string {
	c := m.create
	var lines []string
	bw := min(w-4, 72)
	add := func(s string) {
		lines = append(lines, tuiWrap(s, bw-4)...)
	}
	if c.goal {
		add("A new goal in " + c.project + ":")
	} else {
		add("A new task under " + c.parent + " (" + c.parentTitle + "):")
	}
	lines = append(lines, "")
	add(c.title)
	lines = append(lines, "", p.fg(p.muted).Render("The same as the command:"))
	for _, l := range tuiWrap(m.createCommand(), bw-4) {
		lines = append(lines, p.fg(p.accent).Render(l))
	}
	lines = append(lines, "")
	if c.mode == createSending {
		add("Making it…")
	} else {
		add("It is yours to approve unless you say otherwise later. y makes it, esc goes back.")
	}
	if c.err != "" {
		lines = append(lines, "", p.fg(p.err).Render(c.err))
	}
	box := tuiBox(p, "Make it?", "", lines, bw, len(lines)+2, p.accent)
	out := make([]string, 0, bh)
	for range max((bh-len(box))/2, 0) {
		out = append(out, "")
	}
	for _, l := range box {
		out = append(out, strings.Repeat(" ", max((w-bw)/2, 0))+l)
	}
	return out
}
