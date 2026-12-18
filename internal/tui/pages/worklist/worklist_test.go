package worklist_test

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/pages/worklist"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal"},
		{ID: "g2", Type: "goal", Status: "closed", Title: "Old goal"},
		{ID: "t1", Type: "task", Status: "in_progress", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "open", Title: "Test it", Parent: "g1"},
		{ID: "g3", Type: "goal", Status: "open", Title: "Second goal"},
	}
}

func storeWith(l api.WorkListResponse, err error) *work.Store {
	s, _ := work.New(nil).Update(work.Listed{List: l, Err: err})
	return &s
}

// host runs the page as a program on a work store; sent is every message the page asked the frame to send.
func host(th *theme.Theme, s *work.Store, sent *[]tea.Msg) (*tuitest.Host, *worklist.Page) {
	p := worklist.New(s, th)
	var page common.Page = p
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			page, cmd = page.Update(msg)
			if cmd != nil && sent != nil {
				*sent = append(*sent, cmd())
			}
			return nil
		},
		Draw: func(*theme.Theme) string { return page.View() },
	}, p
}

func text(t *testing.T, s *work.Store, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	var sent []tea.Msg
	h, _ := host(tuitest.PlainTheme(), s, &sent)
	got, ok := tuitest.Run(t, h, 80, 12, append([]tea.Msg{tea.WindowSizeMsg{Width: 80, Height: 8}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	return ansi.Strip(got.Frame()), sent
}

func TestWorkListGolden(t *testing.T) {
	h, _ := host(tuitest.Theme(), storeWith(api.WorkListResponse{Items: items()}, nil), nil)
	tuitest.Golden(t, "goals-and-tasks", h, tea.WindowSizeMsg{Width: 80, Height: 8}, tuitest.Key('j'))
}

func TestJAndKMoveTheSelectionAndStopAtTheEnds(t *testing.T) {
	s := storeWith(api.WorkListResponse{Items: items()}, nil)
	got, _ := text(t, s, tuitest.Key('j'), tuitest.Key('j'))
	assert.Contains(t, got, "▸   Test it")
	got, _ = text(t, s, tuitest.Key('k'))
	assert.Contains(t, got, "▸ First goal")
	got, _ = text(t, s, tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'), tuitest.Key('j'))
	assert.Contains(t, got, "▸ Second goal")
}

func TestEnterAsksTheFrameToOpenTheSelectedItemByRouteAndID(t *testing.T) {
	s := storeWith(api.WorkListResponse{Items: items()}, nil)
	_, sent := text(t, s, tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "task", ID: "t1"}}, sent)
}

func TestNOpensTheGoalFormAndSubmittingAsksTheFrameToCreateIt(t *testing.T) {
	s := storeWith(api.WorkListResponse{Items: items()}, nil)
	typed := func(str string) (out []tea.Msg) {
		for _, r := range str {
			out = append(out, tuitest.Key(r))
		}
		return out
	}
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	msgs := append([]tea.Msg{tuitest.Key('N')}, typed("Ship it")...)
	msgs = append(msgs, tab, tab, tab)
	msgs = append(msgs, typed("ut")...)
	msgs = append(msgs, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	// The host does not feed a command's message back, so the sent form is handed to the page as the frame would.
	submitted := form.Submitted{Tag: "goal", Values: map[string]string{"title": "Ship it", "project": "ut"}}
	got, sent := text(t, s, append(msgs, submitted)...)
	assert.Contains(t, got, "▸ First goal")
	require.Len(t, sent, 2)
	assert.Equal(t, submitted.Values["title"], sent[0].(form.Submitted).Values["title"])
	assert.Equal(t, work.CreateMsg{Req: api.NewWorkRequest{Title: "Ship it", Project: "ut"}}, sent[1])
}

func TestTheGoalFormShowsWhatIsMissingAndSendsNothing(t *testing.T) {
	s := storeWith(api.WorkListResponse{Items: items()}, nil)
	got, sent := text(t, s, tuitest.Key('N'), tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	assert.Contains(t, got, "a title is needed")
	assert.Contains(t, got, "a project is needed")
	assert.Empty(t, sent)
}

func TestCreatedSelectsTheNewGoal(t *testing.T) {
	l := items()
	s := storeWith(api.WorkListResponse{Items: l}, nil)
	got, _ := text(t, s, work.Created{ID: "g3"})
	assert.Contains(t, got, "▸ Second goal")
}

func TestLongListScrollsToKeepTheSelectionInView(t *testing.T) {
	var l api.WorkListResponse
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		l.Items = append(l.Items, api.WorkItem{ID: id, Type: "goal", Status: "open", Title: "goal " + id})
	}
	keys := make([]tea.Msg, 9)
	for i := range keys {
		keys[i] = tuitest.Key('j')
	}
	got, _ := text(t, storeWith(l, nil), keys...)
	assert.Contains(t, got, "▸ goal j")
}

func TestALongTitleIsCutToTheWidthAndDoesNotWrap(t *testing.T) {
	l := api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: strings.Repeat("long ", 40)}}}
	got, _ := text(t, storeWith(l, nil))
	require.Len(t, strings.Split(got, "\n"), 1)
	assert.LessOrEqual(t, ansi.StringWidth(got), 80)
	assert.Contains(t, got, "…")
}

func TestLoadingEmptyAndFailedAreShownPlainly(t *testing.T) {
	empty := work.New(nil)
	got, _ := text(t, &empty)
	assert.Equal(t, "Loading…", got)
	got, _ = text(t, storeWith(api.WorkListResponse{Items: items()[1:2]}, nil), tuitest.Key('j'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, "No open goals.", got)
	got, _ = text(t, storeWith(api.WorkListResponse{}, errors.New("down")))
	assert.Equal(t, "Could not read the work list: down", got)
}
