// Package tui is utena's terminal UI: a frame that pages plug into.
package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/errline"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/header"
	"github.com/eleonorayaya/utena/internal/tui/components/keybar"
	"github.com/eleonorayaya/utena/internal/tui/components/pane"
	"github.com/eleonorayaya/utena/internal/tui/components/toast"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/help"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/layout"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/toasts"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// Options configure the frame.
type Options struct {
	Theme   config.Theme
	NoColor bool
	// Warning is a theme-file problem, shown under ?.
	Warning string
	// Root makes the first page, from the stores and theme the frame keeps current; an empty page when nil.
	Root func(*store.Stores, *theme.Theme) common.Page
	// Work is the server of the work store; with none, the store only applies the messages it is given.
	Work work.Client
	// Artifacts is the server of the artifacts store; with none, the store only applies the messages it is given.
	Artifacts artifacts.Client
	// Comments is the server of the comments store; with none, the store only applies the messages it is given.
	Comments comments.Client
	// Projects is the server of the projects store; with none, the store only applies the messages it is given.
	Projects projects.Client
	// Agents is the client of the agents store; with none, the store only applies the messages it is given.
	Agents agents.Client
	// Diff is the server of the diff store; with none, the store only applies the messages it is given.
	Diff diff.Client
	// Routes make the page for a common.OpenMsg, by route name, from the item's ID, the stores and the theme.
	Routes map[string]func(id string, s *store.Stores, t *theme.Theme) common.Page
}

// Model is the frame. It owns the size, the page stack, the theme and the stack of overlays; it sends each
// part the space left for it as a tea.WindowSizeMsg.
type Model struct {
	opts     Options
	theme    *theme.Theme
	termDark bool
	width    int
	height   int
	pages    []common.Page
	stores   *store.Stores
	toasts   toasts.Store
	keys     GlobalKeys
	header   header.Model
	errline  errline.Model
	toast    toast.Model
	keybar   keybar.Model
	pane     pane.Model
	paneKeys pane.Keys
	live     bool
	paneOpen bool
	goTo     bool
	overlays []common.Overlay
	warning  string

	panel      common.Page
	asPanel    common.Page
	panelFocus bool
	fullscreen bool
	panelKeys  PanelKeys
}

// New builds the frame.
func New(opts Options) *Model {
	ws, as, cs, ps, gs, ds := work.New(opts.Work), artifacts.New(opts.Artifacts), comments.New(opts.Comments), projects.New(opts.Projects), agents.New(opts.Agents), diff.New(opts.Diff)
	m := &Model{opts: opts, stores: &store.Stores{Work: &ws, Artifacts: &as, Comments: &cs, Projects: &ps, Agents: &gs, Diff: &ds}, warning: opts.Warning, keys: DefaultGlobalKeys(), panelKeys: DefaultPanelKeys(), paneKeys: pane.DefaultKeys(), pages: []common.Page{emptyPage{}}}
	m.retheme()
	if opts.Root != nil {
		m.pages = []common.Page{opts.Root(m.stores, m.theme)}
	}
	return m
}

func (m *Model) retheme() {
	dark := m.termDark
	switch m.opts.Theme.Base {
	case "dark":
		dark = true
	case "light":
		dark = false
	}
	// In place: the pages hold this pointer.
	th := theme.New(m.opts.Theme, dark, m.opts.NoColor)
	if m.theme == nil {
		m.theme = th
	} else {
		*m.theme = *th
	}
}

func (m *Model) page() common.Page { return m.pages[len(m.pages)-1] }

// Init asks the terminal for its background so auto themes pick light or dark, starts the work store, and runs the
// root page's Init. The agents store starts when the pane is shown.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.stores.Work.Init(), m.page().Init())
}

// Update gives the stores their messages (a key press also clears the toasts; a failed approve becomes one),
// handles the frame's messages and keys, and hands the rest to the page.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	seen := m.toasts.Seq()
	model, cmd := m.update(msg)
	if m.toasts.Seq() != seen {
		cmd = tea.Batch(cmd, m.toasts.Expiry())
	}
	return model, cmd
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case work.Identified, work.Listed, work.Polled, work.Approved, work.SentBack, work.Completed, work.Edited, work.Created, work.Shown:
		var cmd tea.Cmd
		*m.stores.Work, cmd = m.stores.Work.Update(msg)
		switch a := msg.(type) {
		case work.Approved:
			if a.Err != nil {
				m.toasts, _ = m.toasts.Update(toasts.Toast{Text: "Could not approve " + m.itemName(a.ID), Err: a.Err})
				return m, cmd
			}
			// The task page goes back, and the goal under it selects the next task that needs the person.
			cmds := []tea.Cmd{cmd}
			for i, p := range m.pages {
				var pcmd tea.Cmd
				m.pages[i], pcmd = p.Update(msg)
				cmds = append(cmds, pcmd)
			}
			return m, tea.Batch(cmds...)
		case work.SentBack:
			if a.Err != nil {
				m.toasts, _ = m.toasts.Update(toasts.Toast{Text: "Could not send back " + m.itemName(a.ID), Err: a.Err})
			}
		case work.Completed:
			if a.Err != nil {
				m.toasts, _ = m.toasts.Update(toasts.Toast{Text: "Could not mark " + m.itemName(a.ID) + " done", Err: a.Err})
			}
		case work.Listed:
			p, pcmd := m.page().Update(msg)
			m.pages[len(m.pages)-1] = p
			return m, tea.Batch(cmd, pcmd)
		case work.Edited:
			if a.Err != nil {
				m.toasts, _ = m.toasts.Update(toasts.Toast{Text: "Could not edit " + m.itemName(a.ID), Err: a.Err})
			}
		case work.Created:
			if a.Err != nil {
				m.toasts, _ = m.toasts.Update(toasts.Toast{Text: "Could not create the item", Err: a.Err})
				return m, cmd
			}
			// The page selects the new item; the list it is in is being read again.
			p, pcmd := m.page().Update(msg)
			m.pages[len(m.pages)-1] = p
			return m, tea.Batch(cmd, pcmd)
		}
		return m, tea.Batch(cmd, m.deliver(msg))
	case agents.Listed, agents.Polled, agents.Created, agents.ScreenRead, agents.Answered:
		var cmd tea.Cmd
		*m.stores.Agents, cmd = m.stores.Agents.Update(msg)
		if a, ok := msg.(agents.Answered); ok && a.Err != nil {
			m.toasts, _ = m.toasts.Update(toasts.Toast{Text: a.Message(), Err: a.Err})
		}
		if c, ok := msg.(agents.Created); ok {
			if c.Err != nil {
				m.toasts, _ = m.toasts.Update(toasts.Toast{Text: c.Message(), Err: c.Err})
			}
			// The goal shows its holder once the work list is read again.
			var wcmd tea.Cmd
			*m.stores.Work, wcmd = m.stores.Work.Refresh()
			cmd = tea.Batch(cmd, wcmd)
		}
		return m, tea.Batch(cmd, m.deliver(msg))
	case agents.CreateMsg:
		var cmd tea.Cmd
		*m.stores.Agents, cmd = m.stores.Agents.Create(msg.Req)
		if cmd == nil && m.stores.Agents.Creating() {
			m.toasts, _ = m.toasts.Update(toasts.Toast{Text: "Already starting an agent"})
		}
		return m, tea.Batch(cmd, m.deliver(msg))
	case agents.ReadMsg:
		var cmd tea.Cmd
		*m.stores.Agents, cmd = m.stores.Agents.Read(msg.Agent)
		return m, cmd
	case agents.AnswerMsg:
		var cmd tea.Cmd
		*m.stores.Agents, cmd = m.stores.Agents.Send(msg.Agent, msg.Text)
		return m, cmd
	case pane.Ticked:
		var cmd tea.Cmd
		m.pane, cmd = m.pane.Update(msg)
		return m, cmd
	case work.SendBackMsg:
		var cmd tea.Cmd
		*m.stores.Work, cmd = m.stores.Work.SendBack(msg.ID, msg.Reason)
		return m, cmd
	case work.DoneMsg:
		var cmd tea.Cmd
		*m.stores.Work, cmd = m.stores.Work.Done(msg.ID)
		return m, cmd
	case work.EditMsg:
		var cmd tea.Cmd
		*m.stores.Work, cmd = m.stores.Work.Edit(msg)
		return m, cmd
	case work.CreateMsg:
		var cmd tea.Cmd
		*m.stores.Work, cmd = m.stores.Work.Create(msg.Req)
		return m, cmd
	case work.ApproveMsg:
		var cmd tea.Cmd
		*m.stores.Work, cmd = m.stores.Work.Approve(msg.ID, "")
		return m, cmd
	case artifacts.ListMsg:
		var cmd tea.Cmd
		*m.stores.Artifacts, cmd = m.stores.Artifacts.List(msg.Item)
		return m, cmd
	case artifacts.VersionsMsg:
		var cmd tea.Cmd
		*m.stores.Artifacts, cmd = m.stores.Artifacts.Versions(msg.Item, msg.Name)
		return m, cmd
	case artifacts.ReadMsg:
		var cmd tea.Cmd
		*m.stores.Artifacts, cmd = m.stores.Artifacts.Read(msg.Item, msg.Name, msg.Version)
		return m, cmd
	case diff.FetchMsg:
		var cmd tea.Cmd
		*m.stores.Diff, cmd = m.stores.Diff.Fetch(msg.Item)
		return m, cmd
	case diff.Fetched:
		*m.stores.Diff, _ = m.stores.Diff.Update(msg)
		return m, m.deliver(msg)
	case artifacts.Listed, artifacts.VersionsListed, artifacts.BodyRead:
		*m.stores.Artifacts, _ = m.stores.Artifacts.Update(msg)
		return m, m.deliver(msg)
	case comments.ListMsg:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.List(msg.Ref)
		return m, cmd
	case comments.AddMsg:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.Add(msg.Ref, msg.From, msg.To, msg.Body)
		return m, cmd
	case comments.EditMsg:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.Edit(msg.Ref, msg.Number, msg.Body)
		return m, cmd
	case comments.DeleteMsg:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.Delete(msg.Ref, msg.Number)
		return m, cmd
	case comments.ReplyMsg:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.Reply(msg.Ref, msg.Number, msg.Body)
		return m, cmd
	case comments.ResolveMsg:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.Resolve(msg.Ref, msg.Number)
		return m, cmd
	case comments.SendMsg:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.Send(msg.Item, msg.Body, msg.SendBack)
		return m, cmd
	case comments.Sent:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.Update(msg)
		m.failed("Could not send the review", msg.Err)
		if msg.Err == nil && msg.SendBack {
			var refresh tea.Cmd
			*m.stores.Work, refresh = m.stores.Work.Refresh()
			cmd = tea.Batch(cmd, refresh)
		}
		return m, cmd
	case comments.Added, comments.Edited, comments.Deleted, comments.Replied, comments.Resolved:
		var cmd tea.Cmd
		*m.stores.Comments, cmd = m.stores.Comments.Update(msg)
		switch a := msg.(type) {
		case comments.Added:
			m.failed("Could not write the comment", a.Err)
		case comments.Edited:
			m.failed("Could not change the comment", a.Err)
		case comments.Deleted:
			m.failed("Could not delete the comment", a.Err)
		case comments.Replied:
			m.failed("Could not reply to the comment", a.Err)
		case comments.Resolved:
			m.failed("Could not resolve the comment", a.Err)
		}
		return m, cmd
	case comments.Listed:
		*m.stores.Comments, _ = m.stores.Comments.Update(msg)
		return m, m.deliver(msg)
	case projects.ListMsg:
		var cmd tea.Cmd
		*m.stores.Projects, cmd = m.stores.Projects.List()
		return m, cmd
	case projects.Listed:
		*m.stores.Projects, _ = m.stores.Projects.Update(msg)
		return m, nil
	case toasts.Toast, toasts.Expired:
		m.toasts, _ = m.toasts.Update(msg)
		return m, nil
	}
	switch msg.(type) {
	case common.ShowMsg, common.PushMsg, common.PopMsg, common.BackMsg, common.OpenMsg, common.CloseOverlayMsg:
		m.goTo = false
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, m.resize()
	case tea.BackgroundColorMsg:
		m.termDark = msg.IsDark()
		m.retheme()
		return m, nil
	case common.OpenMsg:
		m.pane = m.pane.Blur()
		if route, ok := m.opts.Routes[msg.Route]; ok {
			return m.Update(common.PushMsg{Page: route(msg.ID, m.stores, m.theme)})
		}
		return m, nil
	case common.ShowPanelMsg:
		return m, m.showPanel(msg.Page)
	case common.ClosePanelMsg:
		return m, m.closePanel()
	case common.CloseOverlayMsg:
		if len(m.overlays) > 0 {
			m.overlays = m.overlays[:len(m.overlays)-1]
		}
		return m, nil
	case common.ShowMsg:
		o, _ := msg.Overlay.Update(m.bodySize())
		m.overlays = append(m.overlays, o)
		return m, nil
	case common.PushMsg:
		m.overlays = nil
		m.closePanelNow()
		page, cmd := msg.Page.Update(m.pageSize())
		m.pages = append(m.pages, page)
		return m, tea.Batch(msg.Page.Init(), cmd)
	case common.BackMsg:
		_, cmd := m.update(common.PopMsg{})
		return m, tea.Batch(cmd, m.deliver(msg))
	case common.PopMsg:
		m.closePanelNow()
		if len(m.pages) > 1 {
			if m.page() == m.asPanel {
				m.asPanel = nil
			}
			m.pages = m.pages[:len(m.pages)-1]
		}
		return m, m.resize()
	case tea.KeyPressMsg:
		if cmd, handled := m.key(msg); handled {
			return m, cmd
		}
	}
	if top := len(m.overlays) - 1; top >= 0 {
		// A paste and the answers of an overlay's own commands belong to the overlay, not the page under it.
		var cmd tea.Cmd
		m.overlays[top], cmd = m.overlays[top].Update(msg)
		return m, cmd
	}
	if _, ok := msg.(tea.KeyPressMsg); ok && m.panelOpen() && m.panelFocus {
		var cmd tea.Cmd
		m.panel, cmd = m.panel.Update(msg)
		return m, cmd
	}
	return m, m.deliver(msg)
}

func (m *Model) deliver(msg tea.Msg) tea.Cmd {
	p, cmd := m.page().Update(msg)
	m.pages[len(m.pages)-1] = p
	if _, isKey := msg.(tea.KeyPressMsg); isKey || !m.panelOpen() {
		return cmd
	}
	var pcmd tea.Cmd
	m.panel, pcmd = m.panel.Update(msg)
	return tea.Batch(cmd, pcmd)
}

// itemName is the title of the work item id, or the id when the list does not have it.
func (m *Model) itemName(id string) string {
	for _, it := range m.stores.Work.Items() {
		if it.ID == id && it.Title != "" {
			return it.Title
		}
	}
	return id
}

// failed shows a toast for an action that failed with err.
func (m *Model) failed(text string, err error) {
	if err != nil {
		m.toasts, _ = m.toasts.Update(toasts.Toast{Text: text, Err: err})
	}
}

// bodySize is the space a page or an overlay gets: the column, and the height under the header.
func (m *Model) bodySize() tea.WindowSizeMsg {
	return tea.WindowSizeMsg{Width: m.column(), Height: BodyHeight(m.height)}
}

func (m *Model) paneShown() bool { return m.paneOpen && m.width >= pane.Width+layout.NarrowWidth }

func (m *Model) space() int {
	if m.paneShown() {
		return m.width - pane.Width
	}
	return m.width
}

// resize tells every part of the frame how much room it has: the one-line header, toast and key bar, and the pages
// and overlays with the chrome taken off.
func (m *Model) resize() tea.Cmd {
	m.reconcilePanel()
	line := tea.WindowSizeMsg{Width: m.column(), Height: 1}
	m.pane, _ = m.pane.Update(tea.WindowSizeMsg{Width: pane.Width, Height: BodyHeight(m.height)})
	m.errline, _ = m.errline.Update(line)
	m.toast, _ = m.toast.Update(line)
	m.keybar, _ = m.keybar.Update(line)
	body, pageSize := m.bodySize(), m.pageSize()
	var cmds []tea.Cmd
	if m.panelOpen() {
		var cmd tea.Cmd
		m.panel, _ = m.panel.Update(common.FullscreenMsg{On: m.fullscreen})
		m.panel, cmd = m.panel.Update(m.panelSize())
		cmds = append(cmds, cmd)
	}
	for i, p := range m.pages {
		var cmd tea.Cmd
		m.pages[i], cmd = p.Update(pageSize)
		cmds = append(cmds, cmd)
	}
	for i, o := range m.overlays {
		m.overlays[i], _ = o.Update(body)
	}
	return tea.Batch(append(cmds, m.syncPane())...)
}

func (m *Model) syncPane() tea.Cmd {
	shown := m.paneShown()
	if shown == m.live {
		return nil
	}
	m.live = shown
	if !shown {
		*m.stores.Agents, m.pane = m.stores.Agents.Stop(), m.pane.Stop()
		return nil
	}
	var read, spin tea.Cmd
	*m.stores.Agents, read = m.stores.Agents.Start()
	m.pane, spin = m.pane.Start()
	return tea.Batch(read, spin)
}

func (m *Model) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if key.Matches(msg, m.keys.ForceQuit) {
		return tea.Quit, true
	}
	if top := len(m.overlays) - 1; top >= 0 {
		var cmd tea.Cmd
		m.overlays[top], cmd = m.overlays[top].Update(msg)
		return cmd, true
	}
	if cmd, handled := m.panelKey(msg); handled {
		return cmd, true
	}
	if m.focusedInput() {
		return nil, false
	}
	if m.goTo {
		m.goTo = false
		return m.goToKey(msg.String()), true
	}
	if m.paneShown() {
		var cmd tea.Cmd
		var handled bool
		if m.pane, cmd, handled = m.pane.Press(msg, m.paneKeys, *m.stores.Agents); handled {
			return cmd, true
		}
	}
	switch {
	case key.Matches(msg, m.keys.Retry) && m.stores.Err() != nil:
		return m.stores.Retry(), true
	case key.Matches(msg, m.keys.Help):
		m.openHelp()
		return nil, true
	case key.Matches(msg, m.keys.Pane):
		m.paneOpen = !m.paneOpen
		m.pane = m.pane.Blur()
		return m.resize(), true
	case key.Matches(msg, m.keys.GoTo):
		m.goTo = true
		return nil, true
	case key.Matches(msg, m.keys.Quit):
		return tea.Quit, true
	}
	return nil, false
}

func (m *Model) goToKey(k string) tea.Cmd {
	switch k {
	case "t":
		m.pages, m.overlays = m.pages[:1], nil
	case "g":
		return func() tea.Msg { return common.OpenMsg{Route: "goals"} }
	case "p":
		shown := m.page()
		if m.panelOpen() && m.panelFocus {
			shown = m.panel
		}
		if p, ok := shown.(common.Parenter); ok && p.ParentID() != "" {
			return common.OpenGoal(p.ParentID())
		}
	case "s", "a":
		m.pane = m.pane.Jump(map[string]pane.Section{"s": pane.Goals, "a": pane.Agents}[k]).Blur()
		m.paneOpen = true
		cmd := m.resize()
		if k == "a" && m.paneShown() {
			m.pane = m.pane.Focus()
		}
		return cmd
	}
	return nil
}

// sideKeys are the keys of the side that has focus: the pane's while it has focus, else the page's.
func (m *Model) sideKeys() keymap.KeyMap {
	if m.paneShown() && m.pane.Focused() {
		return m.pane.KeyMap(m.paneKeys, *m.stores.Agents)
	}
	return m.focusedKeys()
}

// openHelp puts the ? overlay for the page's and the frame's keys on the stack.
func (m *Model) openHelp() {
	o, _ := help.New(m.sideKeys(), m.globalKeys(), m.warning, m.keys.HelpClose, m.keys.Quit).Update(m.bodySize())
	m.overlays = append(m.overlays, o)
}

// offline is the key bar's status: "offline · updated HH:MM" while the server cannot be reached, else nothing.
func (m *Model) offline() string {
	if !m.stores.Offline() {
		return ""
	}
	if at := m.stores.Updated(); !at.IsZero() {
		return "offline · updated " + at.Format("15:04")
	}
	return "offline"
}

// failure is the error line's text: the first fetch error, unless the server is unreachable, which the key bar
// shows.
func (m *Model) failure() string {
	if err := m.stores.Err(); err != nil && !m.stores.Offline() {
		return err.Error()
	}
	return ""
}

// View draws header, body and key bar in the centred column.
func (m *Model) View() tea.View {
	frame, cur := field.ExtractCursor(m.render())
	v := tea.NewView(frame)
	v.Cursor = cur
	v.AltScreen = true
	return v
}

func (m *Model) render() string {
	w, h := m.width, m.height
	if w == 0 || h == 0 {
		return ""
	}
	col := m.column()
	// The header spans the pane and the column when the pane is shown.
	hw := col
	if m.paneShown() {
		hw = w
	}
	hdr, _ := m.header.Update(tea.WindowSizeMsg{Width: hw, Height: 1})
	head := hdr.View(m.theme, m.title(), *m.stores.Work)
	var body, keys string
	if top := len(m.overlays) - 1; top >= 0 {
		body = m.overlays[top].View(m.theme)
		keys = m.keybar.View(m.theme, m.offline(), m.overlays[top].Keys())
	} else {
		body = m.page().View()
		if m.panelOpen() {
			body = m.panelBody()
		}
		global := m.globalKeys()
		global.Pane.SetEnabled(global.Pane.Enabled() && !layout.Narrow(w)) // a phone reaches the side pane through g
		keys = m.keybar.View(m.theme, m.offline(), m.sideKeys(), global)
	}
	out := []string{head, m.errline.View(m.theme, m.failure()), fitHeight(body, BodyHeight(h)), m.toast.View(m.theme, m.toasts), keys}
	if h < chromeLines+1 {
		out = []string{head}
		if m.paneShown() {
			return head
		}
	}
	if !m.paneShown() {
		return center(strings.Join(out, "\n"), col, w)
	}
	return head + "\n" + beside(m.pane.View(m.theme, *m.stores.Work, *m.stores.Agents), center(strings.Join(out[1:], "\n"), col, m.space()), 1)
}
