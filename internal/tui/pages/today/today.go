// Package today is the landing page: what happened since the person was last here, and the goals in progress.
package today

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/heading"
	"github.com/eleonorayaya/utena/internal/tui/components/itemrow"
	"github.com/eleonorayaya/utena/internal/tui/components/since"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/format"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Page is Today. Its own state is the selected goal's ID.
type Page struct {
	keys  keys
	since time.Time
	now   func() time.Time
	sel   string
	line  since.Model
	row   itemrow.Model
}

// New is Today for a person who was last here at last; now is the clock.
func New(last time.Time, now func() time.Time) *Page {
	return &Page{keys: defaultKeys(), since: last, now: now}
}

func (p *Page) Title() string       { return "Today" }
func (p *Page) Keys() keymap.KeyMap { return p.keys.keyMap() }

// Update moves the selection with the keys and passes the size to the parts.
func (p *Page) Update(c common.Context, msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.line, _ = p.line.Update(msg)
		p.row, _ = p.row.Update(msg)
	case tea.KeyPressMsg:
		rows := work.InProgress(c.Work)
		i := p.index(rows)
		switch {
		case key.Matches(msg, p.keys.Next):
			i++
		case key.Matches(msg, p.keys.Prev):
			i--
		default:
			return p, nil
		}
		if len(rows) > 0 {
			p.sel = rows[min(max(i, 0), len(rows)-1)].Goal.ID
		}
	}
	return p, nil
}

// index is the position of the selected goal; the first when it is gone or nothing is selected.
func (p *Page) index(rows []work.Progress) int {
	for i, r := range rows {
		if r.Goal.ID == p.sel {
			return i
		}
	}
	return 0
}

// View draws the since line and In progress, or that the work is loading or could not be read.
func (p *Page) View(c common.Context) string {
	t := c.Theme
	var out []string
	if err := c.Work.Err(); err != nil {
		out = append(out, t.Fg(theme.RoleError).Render("Could not read your work: "+err.Error()),
			t.Fg(theme.RoleTextSecondary).Render("utena tries again every 15 seconds."), "")
	}
	if !c.Work.Loaded() {
		if c.Work.Err() == nil {
			out = append(out, t.Fg(theme.RoleTextMuted).Render("Loading…"))
		}
		return strings.Join(out, "\n")
	}
	done, blocked := work.SinceCounts(c.Work, p.since)
	out = append(out, p.line.View(t, format.SinceText(p.since, p.now()), done, blocked), "", "", heading.View(t, "In progress"), "")
	rows := work.InProgress(c.Work)
	if len(rows) == 0 {
		out = append(out, t.Fg(theme.RoleTextMuted).Render("Nothing is in progress."))
	}
	at := p.index(rows)
	for i, r := range rows {
		out = append(out, p.row.View(t, p.itemRow(r, i == at)), "")
	}
	return strings.Join(out, "\n")
}

func (p *Page) itemRow(r work.Progress, selected bool) itemrow.Row {
	sub, verb := status.Working, "on"
	if r.Blocked {
		sub, verb = status.Blocked, "paused on"
	}
	line := verb + " " + r.Task.Title
	if who := r.Task.Assignee; who != "" {
		line = who[strings.LastIndex(who, ".")+1:] + " " + line
	}
	if at := work.Touched(r.Task); !at.IsZero() {
		line += " · " + format.Age(p.now().Sub(at))
	}
	return itemrow.Row{Lead: status.Progress, Title: r.Goal.Title, Meta: fmt.Sprintf("%d of %d", r.Done, r.Total), Sub: sub, Line: line, Selected: selected}
}
