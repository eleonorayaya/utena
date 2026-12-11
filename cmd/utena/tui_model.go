package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
)

const (
	tuiMinWidth  = 60
	tuiMinHeight = 14
)

type tuiSource struct {
	list    func(ctx context.Context, q api.WorkQuery) (api.WorkListResponse, error)
	show    func(ctx context.Context, id string) (api.WorkShowResponse, error)
	readDoc func(ctx context.Context, path string) ([]byte, error)
	answer  func(ctx context.Context, id, answer, text string) error
	// changeNote replaces note n of an item with text, or removes it when text is nil.
	changeNote func(ctx context.Context, id string, n int, text *string) error
	// addNote appends a note to an item.
	addNote func(ctx context.Context, id, text string) error
	// create is work new: it returns the id of what it made.
	create func(ctx context.Context, req api.NewWorkRequest) (string, error)
	// retitle is work edit --title.
	retitle func(ctx context.Context, id, title string) error
	// cancel is work cancel; reason may be empty.
	cancel func(ctx context.Context, id, reason string) error
	open   func(ctx context.Context, url string) error
	edit   func(ctx context.Context, editor, text string) tea.Cmd

	artifacts    func(ctx context.Context, id string) ([]api.Artifact, error)
	readArtifact func(ctx context.Context, a api.Artifact) ([]byte, error)
	// agentStates is what agent ls reads for one workspace: each agent's state by its WS.NAME.
	agentStates func(ctx context.Context, ws string) (map[string]string, error)
}

type tuiOptions struct {
	ctx     context.Context
	theme   config.Theme
	warning string
	noColor bool
	home    string
	cwd     string
	editor  string
}

type tuiListMsg struct {
	gen  int
	list api.WorkListResponse
	err  error
}

// tuiAgentsMsg is the agent states of the workspaces Working now names.
type tuiAgentsMsg struct {
	gen    int
	states map[string]string
}

type tuiShowMsg struct {
	gen       int
	id        string
	resp      api.WorkShowResponse
	err       error
	artifacts []api.Artifact
	artErr    error
}

type tuiScreen int

const (
	screenNow tuiScreen = iota
	screenGoals
	screenGoal
	screenItem
	screenDoc
)

type tuiItem struct {
	wait      tuiWait
	notes     string
	links     []string
	showErr   string
	docFail   string
	link      int
	ans       tuiAnswer
	ne        tuiNoteEdit
	artifacts []api.Artifact
	artErr    string
	waitsFor  []api.WorkItem
}

type tuiCursor struct {
	id  string
	idx int
}

func (c *tuiCursor) sync(ids []string) {
	if i := slices.Index(ids, c.id); c.id != "" && i >= 0 {
		c.idx = i
		return
	}
	c.idx = max(0, min(c.idx, len(ids)-1))
	c.id = ""
	if len(ids) > 0 {
		c.id = ids[c.idx]
	}
}

func (c *tuiCursor) moveTo(i int, ids []string) {
	if len(ids) == 0 {
		return
	}
	c.idx = max(0, min(i, len(ids)-1))
	c.id = ids[c.idx]
}

type tuiModel struct {
	src      tuiSource
	ctx      context.Context
	clock    func() time.Time
	opts     tuiOptions
	keys     tuiKeys
	w, h     int
	termDark bool
	list     api.WorkListResponse
	data     tuiData
	// agents is each agent's state by WS.NAME, as agent ls reports it; Home shows blocked from it.
	agents    map[string]string
	agentsGen int
	started   bool
	rowKeys   map[string]string
	changed   map[string]bool
	firstSeen map[string]time.Time
	now       tuiCursor
	goals     tuiCursor
	expanded  map[string]bool
	// collapsed are the tasks the Goal page folds; it opens every task with subtasks.
	collapsed map[string]bool
	// me is how the signed-in person is named on a row (the approver of the items I approve).
	me       string
	tasks    tuiCursor
	screen   tuiScreen
	from     tuiScreen
	item     tuiItem
	goalItem tuiItem
	// create is the goal or task being made (t and G).
	create tuiCreate
	// goalOnNotes is true while the Goal page's cursor is in NOTES; goalNote is the selected note (0-based).
	goalOnNotes bool
	goalNote    int
	// goalStart is the first body line the Goal page shows (below its header); goalFresh is set until
	// the page has been drawn once after opening.
	goalStart int
	goalFresh bool
	docFrom   tuiScreen
	// notes are the line notes of every doc, kept until an approve or send-back carries them.
	notes []tuiNote
	// goalViaItem is set when the Goal page was opened by o from an Item: esc goes back to that Item.
	goalViaItem bool
	scroll      int
	help        bool
	filter      string
	filtering   bool
	warning     string
	loadErr     string
	notice      string
	gen         int
	tickGen     int
	showGen     int
	failures    int
	stale       time.Time
	doc         tuiDoc
	docGen      int
	renders     int
	docErr      string
	after       func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
}

func newTUIModel(src tuiSource, clock func() time.Time, opts tuiOptions) *tuiModel {
	ctx := opts.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return &tuiModel{
		src: src, ctx: ctx, clock: clock, opts: opts, keys: newTuiKeys(), w: 80, h: 24, termDark: true, warning: opts.warning,
		expanded: map[string]bool{}, collapsed: map[string]bool{}, rowKeys: map[string]string{}, changed: map[string]bool{}, firstSeen: map[string]time.Time{}, after: tea.Tick,
	}
}

func (m *tuiModel) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.tickCmd(), m.agentsCmd())
}

func (m *tuiModel) filtersArea(area tuiScreen) bool {
	switch area {
	case screenNow:
		return m.screen == screenNow || m.screen == screenItem && m.from == screenNow
	case screenGoals:
		return m.screen == screenGoals || m.screen == screenItem && m.from == screenGoals
	}
	return m.screen == screenGoal || m.screen == screenItem && m.from == screenGoal
}

func (m *tuiModel) matches(area tuiScreen, title, notes string) bool {
	if m.filter == "" || !m.filtersArea(area) {
		return true
	}
	f := strings.ToLower(m.filter)
	return strings.Contains(strings.ToLower(title), f) || strings.Contains(strings.ToLower(notes), f)
}

// visHome is the rows Home shows in its three blocks: To approve, To do, Working now.
func (m *tuiModel) visHome() (approve, todo, working, outside, paused []tuiWait) {
	for _, w := range m.data.waits {
		if !m.matches(screenNow, w.title, homeHay(w)) {
			continue
		}
		if homeBlock(w.kind) == 0 {
			approve = append(approve, w)
		} else {
			todo = append(todo, w)
		}
	}
	for _, w := range m.data.working {
		if m.matches(screenNow, w.title, homeHay(w)) {
			working = append(working, w)
		}
	}
	for _, w := range m.data.outside {
		if m.matches(screenNow, w.title, homeHay(w)) {
			outside = append(outside, w)
		}
	}
	for _, w := range m.data.paused {
		if m.matches(screenNow, w.title, homeHay(w)) {
			paused = append(paused, w)
		}
	}
	return approve, todo, working, outside, paused
}

// visWaits is the one flat list the cursor walks, in block order.
func (m *tuiModel) visWaits() []tuiWait {
	a, t, w, o, p := m.visHome()
	return slices.Concat(a, t, w, o, p)
}

func (m *tuiModel) countKind(kind string) int {
	n := 0
	for _, w := range m.data.waits {
		if w.kind == kind {
			n++
		}
	}
	return n
}

// openTasks is the task rows shown under g: none while it is collapsed. A task
// inside a collapsed goal is not searched by the filter.
func (m *tuiModel) openTasks(g tuiGoal) []tuiTask {
	if !m.expanded[g.item.ID] {
		return nil
	}
	whole := m.matches(screenGoals, g.item.Title, g.item.Notes)
	var out []tuiTask
	for _, t := range flatTasks(g.tasks, 0, func(t tuiTask) bool { return m.expanded[t.item.ID] }) {
		if whole || m.matches(screenGoals, t.item.Title, t.item.Notes) {
			out = append(out, t)
		}
	}
	return out
}

// visGoals is the goal rows: one that matches the filter, or has a visible task that does.
func (m *tuiModel) visGoals() []tuiGoal {
	var out []tuiGoal
	for _, g := range m.data.goals {
		if !g.paused && (m.matches(screenGoals, g.item.Title, g.item.Notes) || len(m.openTasks(g)) > 0) {
			out = append(out, g)
		}
	}
	return out
}

// pausedGoals is the goals with an open pause of their own: dim, at the bottom of Goals, not in the tree.
func (m *tuiModel) pausedGoals() []tuiGoal {
	var out []tuiGoal
	for _, g := range m.data.goals {
		if g.paused && m.matches(screenGoals, g.item.Title, g.item.Notes) {
			out = append(out, g)
		}
	}
	return out
}

// goalRowIDs is the ids of the rows Goals shows, top to bottom: each goal, then
// its tasks when it is expanded. The cursor m.goals walks it.
func (m *tuiModel) goalRowIDs() []string {
	var ids []string
	for _, g := range m.visGoals() {
		ids = append(ids, g.item.ID)
		ids = append(ids, taskIDs(m.openTasks(g))...)
	}
	for _, g := range m.pausedGoals() {
		ids = append(ids, g.item.ID)
	}
	return append(ids, taskIDs(m.goalsPaused())...)
}

// goalTaskWaits is the tasks Goals shows, as the items an Item can open (no goal rows).
func (m *tuiModel) goalTaskWaits() []tuiWait {
	var out []tuiWait
	for _, g := range m.visGoals() {
		for _, t := range m.openTasks(g) {
			out = append(out, t.wait)
		}
	}
	for _, t := range m.goalsPaused() {
		out = append(out, t.wait)
	}
	return out
}

func (m *tuiModel) goalByID(id string) (tuiGoal, bool) {
	for _, g := range m.data.goals {
		if g.item.ID == id {
			return g, true
		}
	}
	return tuiGoal{}, false
}

// taskByID finds a task, however deep, in the goals.
func (m *tuiModel) taskByID(id string) (tuiTask, bool) {
	for _, g := range m.data.goals {
		for _, t := range flatTasks(slices.Concat(g.tasks, g.pausedTasks), 0, func(tuiTask) bool { return true }) {
			if t.item.ID == id {
				return t, true
			}
		}
	}
	return tuiTask{}, false
}

func (m *tuiModel) visTasks() []tuiTask {
	g, ok := m.goalByID(m.goals.id)
	if !ok {
		return nil
	}
	var out []tuiTask
	for _, t := range flatTasks(g.tasks, 0, func(t tuiTask) bool { return !m.collapsed[t.item.ID] }) {
		if m.matches(screenGoal, t.item.Title, t.item.Notes) {
			out = append(out, t)
		}
	}
	return slices.Concat(out, m.visPaused(g))
}

// visPaused is the goal's paused tasks that match the filter, shown apart at the bottom.
func (m *tuiModel) visPaused(g tuiGoal) []tuiTask {
	var out []tuiTask
	for _, t := range g.pausedTasks {
		if m.matches(screenGoal, t.item.Title, t.item.Notes) {
			t.depth = 0
			out = append(out, t)
		}
	}
	return out
}

// goalsPaused is the paused tasks of every goal Goals lists, for its PAUSED section.
func (m *tuiModel) goalsPaused() []tuiTask {
	var out []tuiTask
	for _, g := range m.data.goals {
		for _, t := range g.pausedTasks {
			if m.matches(screenGoals, t.item.Title, t.item.Notes) {
				out = append(out, t)
			}
		}
	}
	return out
}

func (m *tuiModel) itemList() []tuiWait {
	if m.from == screenGoals {
		return m.goalTaskWaits()
	}
	if m.from == screenGoal {
		var out []tuiWait
		for _, t := range m.visTasks() {
			out = append(out, t.wait)
		}
		return out
	}
	return m.visWaits()
}

func (m *tuiModel) itemCursor() *tuiCursor {
	if m.from == screenGoal {
		return &m.tasks
	}
	return &m.now
}

func waitIDs(ws []tuiWait) []string {
	ids := make([]string, len(ws))
	for i, w := range ws {
		ids[i] = w.id
	}
	return ids
}

func taskIDs(ts []tuiTask) []string {
	ids := make([]string, len(ts))
	for i, t := range ts {
		ids[i] = t.item.ID
	}
	return ids
}

func (m *tuiModel) syncCursors() {
	m.now.sync(waitIDs(m.visWaits()))
	m.goals.sync(m.goalRowIDs())
	m.tasks.sync(taskIDs(m.visTasks()))
	m.touch()
}

func (m *tuiModel) touch() {
	switch m.screen {
	case screenNow:
		delete(m.changed, "w:"+m.now.id)
	case screenGoals:
		delete(m.changed, "g:"+m.goals.id)
		delete(m.changed, "t:"+m.goals.id)
	case screenGoal:
		delete(m.changed, "t:"+m.tasks.id)
	}
}

func (m *tuiModel) load(list api.WorkListResponse) tea.Cmd {
	m.list = list
	m.data = deriveTuiData(list)
	for _, it := range list.ToApprove {
		if it.Approver != "" && it.Approver != "none" {
			m.me = whoName(it.Approver)
			break
		}
	}
	now := m.clock()
	for _, rows := range [][]tuiWait{m.data.waits, m.data.outside} {
		for i, w := range rows {
			if w.created != nil {
				continue
			}
			if _, ok := m.firstSeen[w.id]; !ok {
				m.firstSeen[w.id] = now
			}
			rows[i].seen = m.firstSeen[w.id]
		}
	}
	keys := rowKeys(m.data)
	if m.started {
		for k, v := range keys {
			if m.rowKeys[k] != v {
				m.changed[k] = true
			}
		}
	}
	for k := range m.changed {
		if _, ok := keys[k]; !ok {
			delete(m.changed, k)
		}
	}
	m.rowKeys, m.started = keys, true
	m.loadErr = ""
	m.syncCursors()
	m.focusCreated()
	var check tea.Cmd
	switch m.screen {
	case screenItem:
		check = m.reconcileItem(false)
	case screenDoc:
		if w, ok := m.findWait(); ok {
			m.setWait(w)
		}
	case screenGoal:
		if _, ok := m.goalByID(m.goals.id); !ok {
			m.screen = screenGoals
			m.notice = "that Goal is no longer listed"
		}
	}
	return check
}

func rowKeys(d tuiData) map[string]string {
	keys := map[string]string{}
	for _, w := range slices.Concat(d.waits, d.working, d.outside, d.paused) {
		keys["w:"+w.id] = fmt.Sprint(w.id, w.kind, w.title, w.link, w.created, w.task.ID, w.goal.Title)
	}
	for _, g := range d.goals {
		keys["g:"+g.item.ID] = fmt.Sprint(g.item.ID, g.item.Title, g.state, g.open)
		for _, t := range flatTasks(g.tasks, 0, func(tuiTask) bool { return true }) {
			it := t.item
			keys["t:"+it.ID] = fmt.Sprint(it.ID, it.Title, it.Status, it.Assignee, it.Tags, it.After, it.UpdatedAt, t.state)
		}
	}
	return keys
}

func (m *tuiModel) findWait() (tuiWait, bool) {
	for _, w := range m.itemList() {
		if w.id == m.item.wait.id {
			return w, true
		}
	}
	if m.from == screenNow {
		for _, w := range slices.Concat(m.data.waits, m.data.working, m.data.outside, m.data.paused) {
			if w.id == m.item.wait.id {
				return w, true
			}
		}
	}
	return tuiWait{}, false
}

func (m *tuiModel) setWait(w tuiWait) {
	if w.link != m.item.wait.link {
		m.item.docFail = ""
		m.item.link = 0
	}
	m.item.wait = w
}

func (m *tuiModel) reconcileItem(fromDoc bool) tea.Cmd {
	if w, ok := m.findWait(); ok {
		m.setWait(w)
		return nil
	}
	if m.item.wait.kind == kindApproval {
		switch m.item.ans.mode {
		case ansText, ansConfirm:
			return m.checkVanished(false)
		case ansKeys:
			if fromDoc {
				return m.checkVanished(true)
			}
		case ansSending, ansChecking, ansDone, ansGone, ansNoAction:
			return nil
		}
	}
	m.leaveToList()
	return nil
}

func (m *tuiModel) isDark() bool {
	switch m.opts.theme.Base {
	case "dark":
		return true
	case "light":
		return false
	}
	return m.termDark
}

func (m *tuiModel) palette() palette {
	return newPalette(m.opts.theme, m.isDark(), m.opts.noColor)
}

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, m.rerenderCmd()
	case tea.BackgroundColorMsg:
		m.termDark = msg.IsDark()
		return m, m.rerenderCmd()
	case tuiDocMsg:
		return m, m.docReply(msg)
	case tuiEditMsg:
		if cmd, ok := m.noteEditorReply(msg); ok {
			return m, cmd
		}
		if m.docEditReply(msg) {
			return m, nil
		}
		m.editReply(msg)
		return m, nil
	case tuiOpenMsg:
		m.openReply(msg)
		return m, nil
	case tuiTickMsg:
		return m, m.tick(msg)
	case tuiListMsg:
		return m, m.listReply(msg)
	case tuiAgentsMsg:
		if msg.gen == m.agentsGen {
			m.agents = msg.states
		}
		return m, nil
	case tuiAnswerMsg:
		return m, m.answerReply(msg)
	case tuiNoteMsg:
		return m, m.noteEditReply(msg)
	case tuiCreateMsg:
		return m, m.createReply(msg)
	case tea.PasteMsg:
		m.createPaste(msg.Content)
		if m.answerTyping() {
			m.item.ans.add(msg.Content)
		}
		if m.noteEditing() && m.noteTarget().ne.mode == noteEditText {
			m.noteTarget().ne.text += noteOneLine(msg.Content)
		}
	case tuiShowMsg:
		if ok, cmd := m.answerChecked(msg); ok {
			return m, cmd
		}
		it := &m.item
		switch {
		case msg.gen != m.showGen:
			return m, nil
		case m.screen == screenItem && msg.id == m.item.wait.id:
		case m.screen == screenGoal && msg.id == m.goalItem.wait.id:
			it = &m.goalItem
		default:
			return m, nil
		}
		if msg.err != nil {
			it.showErr = fmt.Sprintf("could not read the item: %v", msg.err)
			return m, nil
		}
		it.showErr = ""
		it.notes = msg.resp.Item.Notes
		it.waitsFor = msg.resp.WaitingOn
		it.links = msg.resp.Item.Links
		it.artifacts, it.artErr = msg.artifacts, ""
		if msg.artErr != nil {
			it.artErr = fmt.Sprintf("could not list the artifacts: %v", msg.artErr)
		}
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *tuiModel) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.warning, m.notice, m.docErr, m.item.ans.err = "", "", "", ""
	if m.filtering {
		return m.filterKey(k)
	}
	if m.creating() {
		return m.createKey(k)
	}
	if m.screen == screenDoc && m.doc.typing {
		return m.docTypeKey(k)
	}
	if m.noteEditing() {
		return m.noteEditKey(k)
	}
	if m.answerTyping() {
		return m.answerTextKey(k)
	}
	switch {
	case key.Matches(k, m.keys.quit):
		return m, tea.Quit
	case key.Matches(k, m.keys.redraw):
		return m, tea.ClearScreen
	case key.Matches(k, m.keys.help):
		m.help = !m.help
		return m, nil
	case m.help:
		if key.Matches(k, m.keys.back) {
			m.help = false
		}
		return m, nil
	case m.screen == screenDoc:
		return m.docKey(k)
	case key.Matches(k, m.keys.refresh):
		m.item.docFail = ""
		return m, m.fetch()
	case m.answerLocked():
		return m.answerLockedKey(k)
	case key.Matches(k, m.keys.toNow) && m.screen != screenGoal:
		m.goTo(screenNow)
		return m, nil
	case key.Matches(k, m.keys.toGoals):
		m.goTo(screenGoals)
		return m, nil
	}
	switch m.screen {
	case screenItem:
		return m.itemKey(k)
	case screenGoal:
		return m.goalKey(k)
	}
	return m.listKey(k)
}

func (m *tuiModel) goTo(s tuiScreen) {
	m.goalViaItem = false
	m.screen = s
	m.filter = ""
	m.scroll = 0
	m.syncCursors()
}

func (m *tuiModel) filterKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case k.String() == "ctrl+c":
		return m, tea.Quit
	case key.Matches(k, m.keys.confirm):
		m.filtering = false
	case k.String() == "esc":
		m.filter, m.filtering = "", false
	case k.String() == "backspace":
		if m.filter == "" {
			m.filtering = false
		} else {
			_, n := utf8.DecodeLastRuneInString(m.filter)
			m.filter = m.filter[:len(m.filter)-n]
		}
	case k.Text != "":
		m.filter += k.Text
	}
	m.syncCursors()
	return m, nil
}

func (m *tuiModel) listKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	cur, ids := &m.now, waitIDs(m.visWaits())
	if m.screen == screenGoals {
		cur, ids = &m.goals, m.goalRowIDs()
	}
	switch {
	case key.Matches(k, m.keys.newTask):
		m.createStart(false)
	case key.Matches(k, m.keys.newGoal):
		m.createStart(true)
	case key.Matches(k, m.keys.editTitle) && m.screen == screenGoals:
		m.editStart()
	case key.Matches(k, m.keys.cancel) && m.screen == screenGoals:
		m.cancelStart()
	case key.Matches(k, m.keys.up):
		cur.moveTo(cur.idx-1, ids)
		m.touch()
	case key.Matches(k, m.keys.down):
		cur.moveTo(cur.idx+1, ids)
		m.touch()
	case key.Matches(k, m.keys.docHalfDn) && m.screen == screenNow:
		cur.moveTo(cur.idx+m.homeHalfPage(), ids)
		m.touch()
	case key.Matches(k, m.keys.docHalfUp) && m.screen == screenNow:
		cur.moveTo(cur.idx-m.homeHalfPage(), ids)
		m.touch()
	case key.Matches(k, m.keys.filter):
		m.filtering = true
	case key.Matches(k, m.keys.back):
		m.filter = ""
		m.syncCursors()
	case key.Matches(k, m.keys.tab), key.Matches(k, m.keys.shiftTab):
		if m.screen == screenNow {
			m.goTo(screenGoals)
		} else {
			m.goTo(screenNow)
		}
	case key.Matches(k, m.keys.toggle) && m.screen == screenGoals:
		_, isGoal := m.goalByID(m.goals.id)
		if t, ok := m.taskByID(m.goals.id); isGoal || ok && len(t.subs) > 0 {
			m.expanded[m.goals.id] = !m.expanded[m.goals.id]
			m.syncCursors()
		}
	case key.Matches(k, m.keys.open):
		if m.screen == screenGoals {
			if g, ok := m.goalByID(m.goals.id); ok {
				return m, m.enterGoal(g, false)
			} else if i := slices.Index(waitIDs(m.goalTaskWaits()), m.goals.id); i >= 0 {
				return m, m.openItem(i, screenGoals)
			}
			return m, nil
		}
		return m, m.openItem(m.now.idx, screenNow)
	}
	return m, nil
}

// homeHalfPage is how many Home rows (two lines each) half a screen holds.
func (m *tuiModel) homeHalfPage() int { return max(1, (m.h-4)/4) }

// noteKeyOnItem is true when k is e or x on an Item that can take it.
func (m *tuiModel) noteKeyOnItem(k tea.KeyPressMsg) bool {
	return m.itemWalks() && (key.Matches(k, m.keys.removeNote) || key.Matches(k, m.keys.editNote))
}

// goalNoteCount is how many notes the Goal page shows.
func (m *tuiModel) goalNoteCount() int { return len(api.NoteLines(tuiSafeLines(m.goalItem.notes))) }

// inNotes is true when the Goal page's cursor is on a note.
func (m *tuiModel) inNotes() bool { return m.goalOnNotes && m.goalNoteCount() > 0 }

func (m *tuiModel) goalKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	ids := taskIDs(m.visTasks())
	notes := m.goalNoteCount()
	switch {
	case key.Matches(k, m.keys.newTask):
		m.createStart(false)
	case key.Matches(k, m.keys.newGoal):
		m.createStart(true)
	case key.Matches(k, m.keys.editTitle):
		m.editStart()
	case key.Matches(k, m.keys.cancel):
		m.cancelStart()
	case key.Matches(k, m.keys.noteAdd):
		return m, m.noteAddStart()
	case key.Matches(k, m.keys.pause):
		if m.inNotes() || len(ids) == 0 {
			m.notice = "select a task to pause"
			return m, nil
		}
		cmd := m.openItem(m.tasks.idx, screenGoal)
		m.answerStart(k)
		return m, cmd
	case key.Matches(k, m.keys.editNote), key.Matches(k, m.keys.removeNote):
		if notes == 0 {
			m.notice = "this goal has no notes"
		} else if !m.inNotes() {
			m.notice = "select a note with j/k first"
		} else {
			return m, m.noteEditSelected(min(m.goalNote, notes-1)+1, key.Matches(k, m.keys.removeNote))
		}
	case key.Matches(k, m.keys.linkNext), key.Matches(k, m.keys.linkPrev):
		if notes > 0 && len(ids) > 0 {
			m.goalOnNotes = !m.inNotes()
		}
	case key.Matches(k, m.keys.up):
		switch {
		case m.inNotes():
			m.goalNote = max(min(m.goalNote, notes-1)-1, 0)
		case m.tasks.idx <= 0 && notes > 0:
			m.goalOnNotes, m.goalNote = true, notes-1
		default:
			m.tasks.moveTo(m.tasks.idx-1, ids)
			m.touch()
		}
	case key.Matches(k, m.keys.down):
		switch {
		case m.inNotes() && min(m.goalNote, notes-1) < notes-1:
			m.goalNote = min(m.goalNote, notes-1) + 1
		case m.inNotes():
			if len(ids) > 0 {
				m.goalOnNotes = false
				m.tasks.moveTo(0, ids)
				m.touch()
			}
		default:
			m.tasks.moveTo(m.tasks.idx+1, ids)
			m.touch()
		}
	case key.Matches(k, m.keys.filter):
		m.filtering = true
	case key.Matches(k, m.keys.toggle):
		if t, ok := m.taskByID(m.tasks.id); ok && len(t.subs) > 0 {
			m.collapsed[t.item.ID] = !m.collapsed[t.item.ID]
			m.syncCursors()
		}
	case key.Matches(k, m.keys.back):
		if m.filter != "" {
			m.filter = ""
			m.syncCursors()
		} else if m.goalViaItem {
			m.goalViaItem, m.screen = false, screenItem
			m.syncCursors()
			return m, tea.Batch(m.showCmd(m.item.wait), m.reconcileItem(false))
		} else {
			m.goTo(screenGoals)
		}
	case len(k.Text) == 1 && k.Text >= "1" && k.Text <= "9":
		return m, m.openArtifact(&m.goalItem, int(k.Text[0]-'1'))
	case key.Matches(k, m.keys.open):
		if m.inNotes() {
			return m, nil
		}
		return m, m.openItem(m.tasks.idx, screenGoal)
	}
	return m, nil
}

func (m *tuiModel) itemKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	page := max(m.h/2, 1)
	switch {
	case key.Matches(k, m.keys.back):
		m.screen = m.from
		m.goalViaItem = false
		m.syncCursors()
		if m.screen == screenGoal {
			return m, m.showCmd(m.goalItem.wait)
		}
	case len(k.Text) == 1 && k.Text >= "1" && k.Text <= "9":
		return m, m.openArtifact(&m.item, int(k.Text[0]-'1'))
	case m.answerStart(k):
		return m, m.answerEditCmd()
	case key.Matches(k, m.keys.editTitle):
		m.editStart()
	case key.Matches(k, m.keys.cancel):
		m.cancelStart()
	case m.noteKeyOnItem(k):
		cmd, _ := m.noteEditStart(k)
		return m, cmd
	case key.Matches(k, m.keys.goal):
		if g, ok := m.goalByID(m.item.wait.goal.ID); ok {
			return m, m.enterGoal(g, true)
		}
		m.notice = "that Goal is not listed"
	case key.Matches(k, m.keys.read):
		return m, m.openSelected()
	case key.Matches(k, m.keys.linkNext):
		m.moveLink(1)
	case key.Matches(k, m.keys.linkPrev):
		m.moveLink(-1)
	case key.Matches(k, m.keys.copy):
		return m, m.copySelected()
	case key.Matches(k, m.keys.up):
		m.scroll = max(m.scroll-1, 0)
	case key.Matches(k, m.keys.down):
		m.scroll = min(m.scroll+1, m.itemMaxScroll())
	case key.Matches(k, m.keys.pageUp):
		m.scroll = max(m.scroll-page, 0)
	case key.Matches(k, m.keys.pageDn):
		m.scroll = min(m.scroll+page, m.itemMaxScroll())
	case key.Matches(k, m.keys.top):
		m.scroll = 0
	case key.Matches(k, m.keys.bottom):
		m.scroll = m.itemMaxScroll()
	}
	return m, nil
}

// enterGoal opens the Goal page for g; viaItem makes esc return to the open Item.
func (m *tuiModel) enterGoal(g tuiGoal, viaItem bool) tea.Cmd {
	m.screen, m.filter, m.scroll, m.tasks = screenGoal, "", 0, tuiCursor{}
	m.goals = tuiCursor{id: g.item.ID}
	m.goalViaItem = viaItem
	m.goalItem = tuiItem{wait: tuiWait{id: g.item.ID, title: g.item.Title, kind: kindTask}, notes: g.item.Notes, links: g.item.Links}
	m.goalNote, m.goalStart, m.goalFresh = 0, 0, true
	m.goalOnNotes = len(g.tasks)+len(g.pausedTasks) == 0
	m.syncCursors()
	return m.showCmd(m.goalItem.wait)
}

func (m *tuiModel) itemWalks() bool {
	return m.item.ans.mode == ansKeys || m.item.ans.mode == ansNoAction
}

func (m *tuiModel) openItem(i int, from tuiScreen) tea.Cmd {
	m.from = from
	list := m.itemList()
	if i < 0 || i >= len(list) {
		return nil
	}
	m.docGen++
	m.goalViaItem = false
	if from == screenGoals {
		ids := m.goalRowIDs()
		m.goals.moveTo(slices.Index(ids, list[i].id), ids)
	} else {
		m.itemCursor().moveTo(i, waitIDs(list))
	}
	m.touch()
	m.screen = screenItem
	m.scroll = 0
	m.item = tuiItem{wait: list[i]}
	return m.showCmd(list[i])
}
