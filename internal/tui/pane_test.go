package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/pane"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func withData(m *Model) *Model {
	_, _ = m.Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "g1", Type: "goal", Status: "open", Title: "Ship the pane"}}}})
	_, _ = m.Update(agents.Listed{Agents: []agents.Agent{{Workspace: "ws-a", Name: "impl", State: "working"}}})
	return m
}

func all(m *Model) string { return strings.Join(lines(m), "\n") }

func TestTabOpensAndClosesThePaneAndTheColumnRecentres(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 120, 20))
	indent := func() int { return strings.Index(lines(m)[0], "utena") }
	closed := indent()
	assert.NotContains(t, all(m), "Ship the pane")
	assert.Contains(t, lines(m)[len(lines(m))-1], "tab goals & agents")

	send(m, "tab")
	assert.Contains(t, lines(m)[2], "Goals")
	assert.Contains(t, lines(m)[4], "Ship the pane")
	assert.Contains(t, all(m), "a.impl")
	assert.NotContains(t, all(m), "ws-a")
	assert.Contains(t, lines(m)[2], "│", "the divider runs down the body rows")
	assert.NotContains(t, lines(m)[0], "│")
	assert.Equal(t, 0, indent(), "the header spans the pane and the column")
	row := lines(m)[2]
	assert.Equal(t, pane.Width+(120-pane.Width-ColumnWidth(120-pane.Width))/2, len([]rune(row[:strings.Index(row, "word")])), "the page recentres in the space beside the pane")

	send(m, "tab")
	assert.Equal(t, closed, indent())
}

func TestTheHeaderSpansThePaneAndTheColumn(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 120, 20))
	needs(m, 3)
	send(m, "tab")
	head := lines(m)[0]
	assert.True(t, strings.HasPrefix(head, "utena"), head)
	assert.True(t, strings.HasSuffix(head, "◆ 3 need you"), head)
	assert.Equal(t, 120, len([]rune(head)), "the count sits at the right edge of the whole terminal")
	assert.Contains(t, lines(m)[2], "Goals")
	assert.Contains(t, lines(m)[2], "│")
}

func TestTabDoesNothingAndIsNotListedAt46Columns(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 46, 20))
	before := all(m)
	send(m, "tab")
	assert.Equal(t, before, all(m))
	assert.NotContains(t, all(m), "Goals")
	assert.NotContains(t, lines(m)[len(lines(m))-1], "tab")
}

func TestHelpListsThePaneKeysWhileThePaneHasFocus(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 120, 30))
	send(m, "g")
	send(m, "a")
	send(m, "?")
	body := all(m)
	assert.Contains(t, body, "down")
	assert.Contains(t, body, "back")
	assert.NotContains(t, body, "approve", "the page's keys do not work while the pane has focus")
	deliver(m, send(m, "esc"))
	send(m, "esc")
	send(m, "?")
	assert.Contains(t, all(m), "approve", "help follows the page again once the pane lets go")
}

func TestThePaneDoesNotOpenWhereTheColumnWouldGoNarrow(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 80, 20))
	send(m, "tab")
	assert.NotContains(t, all(m), "Goals")
}

func TestGoToAUnderNinetyColumnsShowsNothingAndTheWiderTerminalShowsThePane(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 80, 20))
	send(m, "g")
	send(m, "a")
	assert.NotContains(t, all(m), "Agents")
	sized(m, 120, 20)
	assert.Contains(t, lines(m)[2], "Agents")
}

func TestGoToKeys(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 120, 20))
	send(m, "g")
	send(m, "a")
	assert.Contains(t, lines(m)[2], "Agents")
	send(m, "g")
	send(m, "s")
	assert.Contains(t, lines(m)[2], "Goals")

	_, _ = m.Update(common.PushMsg{Page: &testPage{theme: m.theme}})
	assert.Len(t, m.pages, 2)
	send(m, "g")
	send(m, "t")
	assert.Len(t, m.pages, 1)
}

func TestAnyOtherKeyAfterGCancelsTheGoTo(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 120, 20))
	send(m, "g")
	send(m, "x")
	send(m, "a")
	assert.NotContains(t, all(m), "Agents")
}

func TestAPendingGDoesNotSurviveANewPage(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 120, 20))
	send(m, "g")
	_, _ = m.Update(common.PushMsg{Page: &testPage{theme: m.theme}})
	send(m, "a")
	assert.NotContains(t, all(m), "Agents")
}

func fire(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		if batch, ok := cmd().(tea.BatchMsg); ok {
			for _, c := range batch {
				fire(c)
			}
		}
	}()
}

func TestTheAgentsAreReadOnlyWhileThePaneIsShown(t *testing.T) {
	fake := tuitest.NewFakeAgents(agents.Agent{Workspace: "ws-a", Name: "impl", State: "idle"})
	m := sized(New(Options{Root: root(&testPage{}), Agents: fake, NoColor: true}), 120, 24)
	fire(m.Init())
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	fire(cmd)
	assert.Zero(t, fake.Calls(), "a closed pane reads nothing")

	fire(send(m, "tab"))
	require.Eventually(t, func() bool { return fake.Calls() == 1 }, 5*time.Second, 10*time.Millisecond)
}

func TestClosingThePaneEndsThePoll(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), Agents: tuitest.NewFakeAgents(), NoColor: true}), 120, 20))
	send(m, "tab")
	_, cmd := m.Update(agents.Polled{Gen: 1})
	assert.NotNil(t, cmd)
	send(m, "tab")
	_, cmd = m.Update(agents.Polled{Gen: 1})
	assert.Nil(t, cmd)
}

func TestAnAgentsReadErrorShowsInThePaneAndNotOnTheErrorLine(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 120, 20))
	_, _ = m.Update(agents.Listed{Err: errors.New("rex down")})
	assert.NotContains(t, all(m), "rex down")
	assert.Empty(t, m.failure())
	send(m, "tab")
	assert.Contains(t, all(m), "could not read agents")
	assert.NotContains(t, all(m), "rex down")
}

// barPage is a page with a selected row.
type barPage struct{ testPage }

func (p *barPage) View() string { return "▍ A selected row" }

func (p *barPage) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	_, cmd := p.testPage.Update(msg)
	return p, cmd
}

func TestOnlyTheFocusedSideShowsTheCursorBar(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&barPage{}), NoColor: true}), 120, 20))
	assert.Equal(t, 1, strings.Count(all(m), "▍"), "the page alone")

	send(m, "tab")
	assert.Equal(t, 1, strings.Count(all(m), "▍"), "the pane open, the page still has the focus")
	assert.Contains(t, all(m), "▍ A selected row")

	send(m, "g")
	send(m, "a")
	assert.Equal(t, 1, strings.Count(all(m), "▍"), "the pane has the focus")
	assert.Contains(t, all(m), "▍ ⠋ a.impl")
	assert.NotContains(t, all(m), "▍ A selected row")
}

func TestAtPhoneWidthTabAndGoToThePaneAreNotListed(t *testing.T) {
	m := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 46, 30))
	assert.NotContains(t, lines(m)[len(lines(m))-1], "tab")

	send(m, "?")
	got := all(m)
	assert.NotContains(t, got, "tab")
	assert.NotContains(t, got, "side pane")
	assert.NotContains(t, got, "agents")
	assert.Equal(t, 3, strings.Count(got, "  go to "), "the chords t, g and p")
	assert.Contains(t, got, "g t     go to the first page")

	wide := withData(sized(New(Options{Root: root(&testPage{}), NoColor: true}), 120, 30))
	send(wide, "?")
	assert.Equal(t, 5, strings.Count(all(wide), "  go to "), "with s and a")
}
