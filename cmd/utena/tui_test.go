package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
)

var tuiClockAt = time.Date(2026, 1, 2, 14, 33, 0, 0, time.UTC)

func tuiClock() time.Time { return tuiClockAt }

func ago(d time.Duration) *time.Time {
	t := tuiClockAt.Add(-d)
	return &t
}

func tuiFixture() api.WorkListResponse {
	goal := func(id, title string) api.WorkItem {
		return api.WorkItem{ID: id, Title: title, Type: "goal", Status: "open", Projects: []string{"demo"}, CreatedAt: ago(48 * time.Hour)}
	}
	task := func(id, title, parent string, mods ...func(*api.WorkItem)) api.WorkItem {
		it := api.WorkItem{ID: id, Title: title, Type: "task", Status: "open", Parent: parent, Projects: []string{"demo"}, CreatedAt: ago(24 * time.Hour)}
		for _, mod := range mods {
			mod(&it)
		}
		return it
	}
	active := func(it *api.WorkItem) { it.Status, it.Assignee = "in_progress", "ws.agent" }
	blocked := func(it *api.WorkItem) {
		it.After = []string{"ut-gz"}
		it.CreatedAt = ago(12 * time.Minute)
		it.Notes = "Paused on a decision: keep the 30 s limit or raise it?"
	}
	marked := func(link string, age time.Duration) func(*api.WorkItem) {
		return func(it *api.WorkItem) {
			it.Done, it.Approver, it.Links, it.CreatedAt = true, "person:ann", []string{link}, ago(age)
		}
	}
	list := api.WorkListResponse{
		Items: []api.WorkItem{
			goal("ut-p1", "Shared server storage"), goal("ut-p2", "Sign-off flow"), goal("ut-p3", "Login discovery"), goal("ut-p4", "Retry queue for outbound mail"),
			goal("ut-p5", "Dashboard"), goal("ut-p6", "Nightly export job"), goal("ut-p7", "Settings page redesign"), goal("ut-p8", "Mobile client"),
			task("ut-p1.1", "Move work storage to one shared server?", "ut-p1", marked("docs/storage-design.md", 2*time.Hour)),
			task("ut-p2.1", "Make approvals a first-class answer?", "ut-p2", marked("docs/approvals-plan.md", 3*time.Hour)),
			task("ut-p3.1", "Find the login server from the server address?", "ut-p3", marked("docs/login-plan.md", 5*time.Hour)),
			task("ut-p4.1", "Dead-letter report", "ut-p4", blocked),
			task("ut-p5.1", "Chart the totals", "ut-p5", active),
			task("ut-p6.1", "Write the export", "ut-p6", active),
			task("ut-p7.1", "Move the settings", "ut-p7", active),
			task("ut-p8.1", "Set up the project", "ut-p8"),
		},
		WaitingOn: []api.WorkItem{
			{ID: "ut-gz", Title: "Waiting for the limit decision", Type: "gate", Status: "open", AwaitType: api.AwaitPause, CreatedAt: ago(12 * time.Minute)},
		},
	}
	for _, it := range list.Items {
		if it.Done {
			list.ToApprove = append(list.ToApprove, it)
		}
	}
	return list
}

type tuiFake struct {
	docs       map[string][]byte
	docErrs    map[string]error
	reads      []string
	ctxs       []context.Context
	lists      int
	shows      []string
	list       api.WorkListResponse
	listErr    error
	showFn     func(id string) (api.WorkShowResponse, error)
	answers    [][3]string
	answerFn   func(id, answer, text string) error
	opens      []string
	openErr    error
	edits      [][2]string
	editMsg    tuiEditMsg
	noteOps    []string
	creates    []api.NewWorkRequest
	cancels    []string
	cancelErr  error
	retitles   []string
	retitleErr error
	createID   string
	createErr  error
	noteErr    error
	// agents is the state of each agent by workspace, as agent ls reads it; agentCalls is the workspaces asked.
	agents     map[string]map[string]string
	agentCalls []string
}

func (f *tuiFake) source() tuiSource {
	return tuiSource{
		list: func(ctx context.Context, _ api.WorkQuery) (api.WorkListResponse, error) {
			f.ctxs = append(f.ctxs, ctx)
			f.lists++
			return f.list, f.listErr
		},
		show: func(_ context.Context, id string) (api.WorkShowResponse, error) {
			f.shows = append(f.shows, id)
			if f.showFn != nil {
				return f.showFn(id)
			}
			return api.WorkShowResponse{Item: api.WorkItem{ID: id}}, nil
		},
		answer: func(_ context.Context, id, answer, text string) error {
			f.answers = append(f.answers, [3]string{id, answer, text})
			if f.answerFn != nil {
				return f.answerFn(id, answer, text)
			}
			return nil
		},
		changeNote: func(_ context.Context, id string, n int, text *string) error {
			op := fmt.Sprintf("%s %d remove", id, n)
			if text != nil {
				op = fmt.Sprintf("%s %d edit %s", id, n, *text)
			}
			f.noteOps = append(f.noteOps, op)
			return f.noteErr
		},
		cancel: func(_ context.Context, id, reason string) error {
			f.cancels = append(f.cancels, id+" "+reason)
			return f.cancelErr
		},
		retitle: func(_ context.Context, id, title string) error {
			f.retitles = append(f.retitles, id+" "+title)
			return f.retitleErr
		},
		create: func(_ context.Context, req api.NewWorkRequest) (string, error) {
			f.creates = append(f.creates, req)
			if f.createErr != nil {
				return "", f.createErr
			}
			return f.createID, nil
		},
		addNote: func(_ context.Context, id, text string) error {
			f.noteOps = append(f.noteOps, fmt.Sprintf("%s add %s", id, text))
			return f.noteErr
		},
		edit: func(_ context.Context, editor, text string) tea.Cmd {
			f.edits = append(f.edits, [2]string{editor, text})
			return func() tea.Msg { return f.editMsg }
		},
		open: func(_ context.Context, url string) error {
			f.opens = append(f.opens, url)
			return f.openErr
		},
		agentStates: func(_ context.Context, ws string) (map[string]string, error) {
			f.agentCalls = append(f.agentCalls, ws)
			out := map[string]string{}
			for name, state := range f.agents[ws] {
				out[ws+"."+name] = state
			}
			return out, nil
		},
		readDoc: func(_ context.Context, path string) ([]byte, error) {
			f.reads = append(f.reads, path)
			if err := f.docErrs[path]; err != nil {
				return nil, err
			}
			if b, ok := f.docs[path]; ok {
				return b, nil
			}
			return nil, errDocNotFound
		},
	}
}

func newTestModel(f *tuiFake, opts tuiOptions, w, h int) *tuiModel {
	if opts.home == "" {
		opts.home = "/home/user"
	}
	if opts.cwd == "" {
		opts.cwd = "/work"
	}
	m := newTUIModel(f.source(), tuiClock, opts)
	m.after = func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return func() tea.Msg { return nil } }
	m.load(f.list)
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func press(m *tuiModel, name string) tea.Cmd {
	var k tea.KeyPressMsg
	switch name {
	case "up":
		k = tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		k = tea.KeyPressMsg{Code: tea.KeyDown}
	case "enter":
		k = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		k = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "pgdown":
		k = tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "tab":
		k = tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		k = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "backspace":
		k = tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "left":
		k = tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		k = tea.KeyPressMsg{Code: tea.KeyRight}
	case "home":
		k = tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		k = tea.KeyPressMsg{Code: tea.KeyEnd}
	case "pgup":
		k = tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "space":
		k = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "ctrl+c", "ctrl+f", "ctrl+b", "ctrl+d", "ctrl+u", "ctrl+e":
		k = tea.KeyPressMsg{Code: rune(name[5]), Mod: tea.ModCtrl}
	default:
		k = tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
	}
	_, cmd := m.Update(k)
	return cmd
}

func settle(m *tuiModel, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			settle(m, c)
		}
		return
	}
	m.Update(msg)
}

func plain(m *tuiModel) string { return ansi.Strip(m.View().Content) }

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if os.Getenv("UTENA_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs from its golden\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

func checkShape(t *testing.T, view string, w, h int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > h {
		t.Errorf("%d lines at height %d", len(lines), h)
	}
	for _, l := range lines {
		if ansi.StringWidth(l) > w {
			t.Errorf("a line is %d wide at width %d: %q", ansi.StringWidth(l), w, l)
		}
	}
}

func TestTUIModel_HomeAndItemMatchTheGoldens(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) {
			return api.WorkShowResponse{Item: api.WorkItem{ID: id, Notes: "The client would find the login server from the server address.\nThe stricter of the two bypass lists would win."}}, nil
		}}
		m := newTestModel(f, tuiOptions{}, w, h)
		now := plain(m)
		checkShape(t, now, w, h)
		golden(t, fmt.Sprintf("tui_home_%dx%d", w, h), now)

		settle(m, press(m, "enter"))
		item := plain(m)
		checkShape(t, item, w, h)
		golden(t, fmt.Sprintf("tui_item_%dx%d", w, h), item)
	}
}

func TestTUIModel_TooSmallSaysSo(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{59, 24}, {120, 13}, {40, 10}} {
		m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, size[0], size[1])
		view := plain(m)
		if !strings.Contains(view, "utena tui needs at least 60×14") {
			t.Errorf("%v: %q", size, view)
		}
		checkShape(t, view, size[0], size[1])
	}
	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 60, 14)
	if strings.Contains(plain(m), "needs at least") {
		t.Error("60x14 is big enough")
	}
	golden(t, "tui_toosmall_40x10", plain(newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 40, 10)))
}

func TestTUIModel_RefreshCallsTheSourceOnceAndKeepsTheCursorByID(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	press(m, "down")
	equal(t, "ut-p2.1", m.now.id)

	older := tuiFixture()
	older.WaitingOn = append(older.WaitingOn, api.WorkItem{ID: "ut-g0", Title: "An older wait", Type: "gate", Status: "open", AwaitType: "human", CreatedAt: ago(30 * time.Hour)})
	f.list = older
	settle(m, press(m, "r"))
	equal(t, 1, f.lists)
	equal(t, "ut-p2.1", m.now.id)
	equal(t, m.data.waits[m.now.idx].id, "ut-p2.1")
	equal(t, 3, len(m.data.waits), "an outside wait is not a To do row")
	equal(t, 1, len(m.data.outside))
	equal(t, 0, len(f.shows))
}

func TestTUIModel_RefreshOnAnItemReadsTheItemToo(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	equal(t, []string{"ut-p3.1"}, f.shows)
	settle(m, press(m, "r"))
	equal(t, 1, f.lists)
	equal(t, []string{"ut-p3.1", "ut-p3.1"}, f.shows)
}

func TestTUIModel_AWaitThatVanishesSendsTheItemBackToNow(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	equal(t, screenItem, m.screen)
	gone := tuiFixture()
	dropTask(&gone, "ut-p3.1")
	f.list = gone
	settle(m, press(m, "r"))
	equal(t, screenNow, m.screen)
	if !strings.Contains(plain(m), "that item no longer waits on you") {
		t.Error(plain(m))
	}
}

func TestTUIModel_AFailedRefreshKeepsTheDataAndSaysWhy(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	f.listErr = errors.New("the server said no")
	settle(m, press(m, "r"))
	view := plain(m)
	if !strings.Contains(view, "could not refresh the work: the server said no") || !strings.Contains(view, "Make approvals a first-class answer?") {
		t.Error(view)
	}
	f.listErr = nil
	settle(m, press(m, "r"))
	if strings.Contains(plain(m), "could not refresh") {
		t.Error("the error stays after a good refresh")
	}
}

func TestTUIModel_TheItemFallsBackToTheListWhenShowFails(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), showFn: func(string) (api.WorkShowResponse, error) { return api.WorkShowResponse{}, errors.New("no such gate") }}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	view := plain(m)
	for _, want := range []string{"could not read the item: no such gate", "Find the login server from the server address?", "docs/login-plan.md"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q\n%s", want, view)
		}
	}
}

func TestTUIModel_AStaleShowReplyIsIgnored(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 120, 35)
	press(m, "enter")
	m.Update(tuiShowMsg{gen: m.showGen, id: "ut-p1.1", resp: api.WorkShowResponse{Item: api.WorkItem{Notes: "from another item"}}})
	equal(t, "", m.item.notes)
	m.Update(tuiShowMsg{gen: m.showGen - 1, id: "ut-p3.1", resp: api.WorkShowResponse{Item: api.WorkItem{Notes: "an older read"}}})
	equal(t, "", m.item.notes)
	m.Update(tuiShowMsg{gen: m.showGen, id: "ut-p3.1", resp: api.WorkShowResponse{Item: api.WorkItem{Notes: "mine"}}})
	equal(t, "mine", m.item.notes)
}

func TestTUIModel_UpAndDownNeverSwitchTheItem(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	settle(m, press(m, "enter"))
	for _, k := range []string{"down", "j", "up", "k", "up"} {
		settle(m, press(m, k))
		equal(t, "ut-p3.1", m.item.wait.id)
	}
	equal(t, []string{"ut-p3.1"}, f.shows)
	press(m, "esc")
	equal(t, screenNow, m.screen)
	equal(t, "ut-p3.1", m.now.id)
}

func TestTUIModel_TheHundredItemLimitIsSaid(t *testing.T) {
	t.Parallel()

	list := tuiFixture()
	for i := len(list.Items); i < api.WorkListLimit; i++ {
		list.Items = append(list.Items, api.WorkItem{ID: fmt.Sprintf("ut-x%d", i), Title: "Filler", Type: "task", Status: "open"})
	}
	m := newTestModel(&tuiFake{list: list}, tuiOptions{}, 120, 35)
	if !strings.Contains(plain(m), "100 items (the server's limit: more may exist)") {
		t.Error(plain(m))
	}
	small := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 120, 35)
	if strings.Contains(plain(small), "100 items") {
		t.Error("the message shows with fewer items")
	}
}

func TestTUIModel_HelpListsTheKeysAndTheThemeWarning(t *testing.T) {
	t.Parallel()

	warning := "theme.json: not valid theme JSON (x); using the default theme"
	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{warning: warning}, 120, 35)
	if !strings.Contains(plain(m), warning) {
		t.Error("the warning is not on the first screen")
	}
	press(m, "?")
	help := plain(m)
	checkShape(t, help, 120, 35)
	for _, want := range []string{"Keys", "open", "refresh", "quit", "theme.json: not valid theme JSON (x); using the default", "theme"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q\n%s", want, help)
		}
	}
	press(m, "esc")
	view := plain(m)
	if strings.Contains(view, "Keys") || strings.Contains(view, warning) {
		t.Errorf("the warning or the help stays after the first key\n%s", view)
	}
	press(m, "?")
	if !strings.Contains(plain(m), "theme.json: not valid theme JSON (x); using the default") {
		t.Error("help does not repeat the warning")
	}
}

func TestTUIModel_QuitKeysQuit(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"q", "ctrl+c"} {
		m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 80, 24)
		cmd := press(m, name)
		if cmd == nil {
			t.Fatalf("%s gave no command", name)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s did not quit", name)
		}
	}
}

func TestTUIModel_NoColorHasNoColourCodesAndColourHasSome(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}} {
		f := &tuiFake{list: tuiFixture()}
		plainModel := newTestModel(f, tuiOptions{noColor: true}, size[0], size[1])
		settle(plainModel, press(plainModel, "enter"))
		for _, view := range []string{plainModel.View().Content} {
			if strings.Contains(view, "\x1b[") {
				t.Errorf("NO_COLOR view has escape codes at %v", size)
			}
		}
		press(plainModel, "esc")
		if strings.Contains(plainModel.View().Content, "\x1b[") {
			t.Errorf("NO_COLOR Now view has escape codes at %v", size)
		}
		colour := newTestModel(f, tuiOptions{}, size[0], size[1])
		if !strings.Contains(colour.View().Content, "\x1b[") {
			t.Error("the coloured view has no escape codes")
		}
		equal(t, plain(colour), plain(plainModel))
	}
}

func TestTUIModel_TheThemeChangesTheColoursButNotTheWords(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	theme := config.Theme{Base: "light", Tokens: map[string]config.ThemeColor{"wait": {Light: "#123456", Dark: "#654321"}}}
	themed := newTestModel(f, tuiOptions{theme: theme}, 120, 35)
	def := newTestModel(f, tuiOptions{}, 120, 35)
	if themed.View().Content == def.View().Content {
		t.Error("the theme changed nothing")
	}
	if !strings.Contains(themed.View().Content, "18;52;86") {
		t.Error("the light half of wait is not in the view")
	}
	equal(t, plain(def), plain(themed))
}

func TestTUIModel_TheBackgroundAnswerPicksLightOrDark(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := newTestModel(f, tuiOptions{}, 120, 35)
	equal(t, true, m.isDark())
	m.Update(tea.BackgroundColorMsg{Color: lightColor{}})
	equal(t, false, m.isDark())
	forced := newTestModel(f, tuiOptions{theme: config.Theme{Base: "dark"}}, 120, 35)
	forced.Update(tea.BackgroundColorMsg{Color: lightColor{}})
	equal(t, true, forced.isDark())
}

type lightColor struct{}

func (lightColor) RGBA() (r, g, b, a uint32) { return 0xffff, 0xffff, 0xffff, 0xffff }
