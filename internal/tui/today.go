package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
)

// TodayGoal is a goal with work going on under it: one row of In progress.
type TodayGoal struct {
	Title string
	// Done and Total count the goal's tasks.
	Done, Total int
	// Line is what matters now: who is on which task, or that it is paused.
	Line   string
	Paused bool
}

// TodayData is what Today shows, derived from the work list.
type TodayData struct {
	Since   time.Time
	Done    int
	Blocked int
	Goals   []TodayGoal
	// PausedGoals are goals paused as a whole: one dim line each, nothing to act on.
	PausedGoals []string
}

// BuildToday derives Today from the full work list (open and closed items, with the waits): the goals with a
// task in progress, how many tasks closed after since, and how many tasks are paused.
func BuildToday(list api.WorkListResponse, since, now time.Time) TodayData {
	d := TodayData{Since: since}
	byID := map[string]api.WorkItem{}
	for _, it := range list.Items {
		byID[it.ID] = it
	}
	pauses := map[string]bool{}
	for _, g := range list.WaitingOn {
		if g.AwaitType == api.AwaitPause {
			pauses[g.ID] = true
		}
	}
	paused := func(it api.WorkItem) bool {
		for _, a := range it.After {
			if pauses[a] {
				return true
			}
		}
		return false
	}
	goalOf := func(it api.WorkItem) (api.WorkItem, bool) {
		for range 16 {
			p, ok := byID[it.Parent]
			if !ok {
				return api.WorkItem{}, false
			}
			if p.Type == "goal" {
				return p, true
			}
			it = p
		}
		return api.WorkItem{}, false
	}
	type acc struct {
		goal        api.WorkItem
		done, total int
		best        *api.WorkItem
		bestPaused  bool
		activity    time.Time
	}
	goals := map[string]*acc{}
	get := func(g api.WorkItem) *acc {
		if goals[g.ID] == nil {
			goals[g.ID] = &acc{goal: g}
		}
		return goals[g.ID]
	}
	for _, it := range list.Items {
		if it.Type == "gate" || it.AwaitType != "" || it.Type == "goal" {
			continue
		}
		closed := it.Status == "closed"
		if closed && it.ClosedAt != nil && it.ClosedAt.After(since) {
			d.Done++
		}
		if !closed && paused(it) {
			d.Blocked++
		}
		g, ok := goalOf(it)
		if !ok || g.Status == "closed" {
			continue
		}
		a := get(g)
		if it.Parent == g.ID {
			a.total++
			if closed {
				a.done++
			}
		}
		if it.Status != "in_progress" {
			continue
		}
		p := paused(it)
		t := stamp(it)
		cur := it
		switch {
		case a.best == nil, p && !a.bestPaused, p == a.bestPaused && t.After(a.activity):
			a.best, a.bestPaused = &cur, p
		}
		if t.After(a.activity) {
			a.activity = t
		}
	}
	for _, it := range list.Items {
		if it.Type == "goal" && it.Status != "closed" && paused(it) {
			d.PausedGoals = append(d.PausedGoals, it.Title)
		}
	}
	sort.Strings(d.PausedGoals)
	var running []*acc
	for _, a := range goals {
		if a.best != nil && !paused(a.goal) {
			running = append(running, a)
		}
	}
	sort.Slice(running, func(i, j int) bool {
		if !running[i].activity.Equal(running[j].activity) {
			return running[i].activity.After(running[j].activity)
		}
		return running[i].goal.ID < running[j].goal.ID
	})
	for _, a := range running {
		d.Goals = append(d.Goals, TodayGoal{Title: a.goal.Title, Done: a.done, Total: a.total, Line: workLine(*a.best, a.bestPaused, now), Paused: a.bestPaused})
	}
	return d
}

func stamp(it api.WorkItem) time.Time {
	if it.UpdatedAt != nil {
		return *it.UpdatedAt
	}
	if it.CreatedAt != nil {
		return *it.CreatedAt
	}
	return time.Time{}
}

func workLine(it api.WorkItem, paused bool, now time.Time) string {
	who := it.Assignee
	if i := strings.LastIndex(who, "."); i >= 0 {
		who = who[i+1:]
	}
	var b strings.Builder
	if who != "" {
		b.WriteString(who + " ")
	}
	if paused {
		b.WriteString("paused ")
	}
	if who != "" || paused {
		b.WriteString("on ")
	}
	b.WriteString(it.Title)
	if t := stamp(it); !t.IsZero() {
		b.WriteString(" · " + Age(now.Sub(t)))
	}
	return b.String()
}

// Age is a short age: 12m, 3h, 2d.
func Age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// SinceText is when the person was last here: a clock time today or yesterday, else the date.
func SinceText(since, now time.Time) string {
	since = since.In(now.Location())
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch {
	case !since.Before(today):
		return since.Format("15:04")
	case !since.Before(today.AddDate(0, 0, -1)):
		return since.Format("15:04") + " yesterday"
	}
	return since.Format("Mon 2 Jan")
}

// TodayOptions connect Today to the server and the clock.
type TodayOptions struct {
	// List reads every work item, open and closed, with the waits.
	List func(context.Context) (api.WorkListResponse, error)
	// Since is when the person was last here; zero when unknown.
	Since time.Time
	Now   func() time.Time
	Ctx   context.Context
}

type todayLoadedMsg struct {
	data TodayData
	err  error
}

// TodayPage is the landing view: the since line and In progress.
type TodayPage struct {
	opts    TodayOptions
	data    TodayData
	loaded  bool
	err     error
	sel     int
	updated time.Time
}

// NewToday builds Today; the frame loads it on start.
func NewToday(opts TodayOptions) *TodayPage {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Ctx == nil {
		opts.Ctx = context.Background()
	}
	return &TodayPage{opts: opts}
}

func (p *TodayPage) Title() string { return "Today" }

func (p *TodayPage) Keys() []Key { return []Key{{"j k", "move"}, {"r", "refresh"}} }

func (p *TodayPage) MoreKeys() []Key {
	return []Key{{"↑ ↓", "move"}, {"g g", "first"}, {"G", "last"}}
}

// Init loads the list.
func (p *TodayPage) Init() tea.Cmd { return p.load() }

func (p *TodayPage) load() tea.Cmd {
	opts := p.opts
	return func() tea.Msg {
		list, err := opts.List(opts.Ctx)
		if err != nil {
			return todayLoadedMsg{err: err}
		}
		now := opts.Now()
		since := opts.Since
		if since.IsZero() {
			since = now.Add(-24 * time.Hour)
		}
		return todayLoadedMsg{data: BuildToday(list, since, now)}
	}
}

func (p *TodayPage) Update(msg tea.Msg) (Page, tea.Cmd) {
	switch msg := msg.(type) {
	case todayLoadedMsg:
		p.err = msg.err
		if msg.err == nil {
			p.data, p.loaded = msg.data, true
			p.updated = p.opts.Now()
			p.sel = min(p.sel, max(len(p.data.Goals)-1, 0))
		}
	case tea.KeyPressMsg:
		switch msg.String() {
		case "j", "down":
			p.sel = min(p.sel+1, max(len(p.data.Goals)-1, 0))
		case "k", "up":
			p.sel = max(p.sel-1, 0)
		case "G":
			p.sel = max(len(p.data.Goals)-1, 0)
		case "g":
			p.sel = 0
		case "r":
			return p, p.load()
		}
	}
	return p, nil
}

// phoneWidth is the column width under which Today stacks what sits side by side.
const phoneWidth = 52

func (p *TodayPage) View(c Context) string {
	t := c.Theme
	var out []string
	if p.err != nil {
		out = append(out, t.Fg(RoleError).Render("Could not load your work: "+p.err.Error()), t.Fg(RoleTextSecondary).Render("Press r to try again."), "")
	}
	if !p.loaded {
		if p.err == nil {
			out = append(out, t.Fg(RoleTextMuted).Render("Loading…"))
		}
		return strings.Join(out, "\n")
	}
	out = append(out, p.sinceLines(c)...)
	out = append(out, "", "", t.Bold(RoleTextStrong).Render("In progress"), "")
	if len(p.data.Goals) == 0 {
		out = append(out, t.Fg(RoleTextMuted).Render("Nothing is in progress."))
	}
	for i, g := range p.data.Goals {
		out = append(out, p.goalLines(c, g, i == p.sel)...)
		out = append(out, "")
	}
	for _, title := range p.data.PausedGoals {
		out = append(out, t.Fg(RoleTextFaint).Render("  ‖ "+title+" · paused"))
	}
	return strings.Join(out, "\n")
}

func (p *TodayPage) sinceLines(c Context) []string {
	t := c.Theme
	head := t.Fg(RoleTextMuted).Render("Since " + SinceText(p.sinceTime(), p.opts.Now()))
	var parts []string
	if n := p.data.Done; n > 0 {
		parts = append(parts, fmt.Sprintf("%d done", n))
	}
	if n := p.data.Blocked; n > 0 {
		parts = append(parts, fmt.Sprintf("%d blocked", n))
	}
	stats := t.Fg(RoleText).Render(strings.Join(parts, " · "))
	if len(parts) == 0 {
		stats = t.Fg(RoleTextMuted).Render("nothing new")
	}
	if c.Width < phoneWidth {
		return []string{head, stats}
	}
	return []string{head + "  " + stats}
}

func (p *TodayPage) sinceTime() time.Time {
	if p.opts.Since.IsZero() {
		return p.opts.Now().Add(-24 * time.Hour)
	}
	return p.opts.Since
}

func (p *TodayPage) goalLines(c Context, g TodayGoal, selected bool) []string {
	t := c.Theme
	bar := " "
	if selected {
		bar = t.Fg(RoleBrand).Render("▍")
	}
	title := t.Fg(RoleTextStrong)
	if selected {
		title = t.Bold(RoleTextStrong)
	}
	count := t.Fg(RoleTextMuted).Render(fmt.Sprintf("%d of %d", g.Done, g.Total))
	inner := c.Width - 2
	head := t.Fg(RoleProgress).Render("◐") + " " + title.Render(g.Title)
	glyph, role := "●", RoleWorking
	if g.Paused {
		glyph, role = "!", RoleBlocked
	}
	lineRole := RoleTextMuted
	if g.Paused {
		lineRole = RoleText
	}
	second := "  " + t.Fg(role).Render(glyph) + " " + t.Fg(lineRole).Render(g.Line)
	if c.Width < phoneWidth {
		return []string{bar + " " + fit(head, inner), "  " + fit(second, inner), "     " + count}
	}
	return []string{bar + " " + spread(head, count, inner), "  " + fit(second, inner)}
}
