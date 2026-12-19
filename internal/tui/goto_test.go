package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/theme"
)

// titled is a page with its own title, so a test sees which route opened it.
type titled struct {
	testPage
	title, parent string
}

func (p *titled) Title() string    { return p.title }
func (p *titled) ParentID() string { return p.parent }
func (p *titled) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	_, cmd := p.testPage.Update(msg)
	return p, cmd
}

func goToModel(first common.Page) *Model {
	route := func(name string) func(string, *store.Stores, *theme.Theme) common.Page {
		return func(id string, _ *store.Stores, _ *theme.Theme) common.Page {
			return &titled{title: name + " " + id}
		}
	}
	m := New(Options{
		Root:   func(*store.Stores, *theme.Theme) common.Page { return first },
		Routes: map[string]func(string, *store.Stores, *theme.Theme) common.Page{"goals": route("Goals"), "goal": route("Goal")},
	})
	sized(m, 120, 20)
	return m
}

func TestGoToGOpensTheGoalsPage(t *testing.T) {
	m := goToModel(&titled{title: "Today"})
	send(m, "g")
	drain(m, send(m, "g"))
	assert.Equal(t, "Goals ", m.page().Title())
	assert.Len(t, m.pages, 2)
}

func TestAPageOpenedByGoToIsSizedAtOnce(t *testing.T) {
	m := goToModel(&titled{title: "Task t1", parent: "g1"})
	send(m, "g")
	drain(m, send(m, "g"))
	goals, ok := m.page().(*titled)
	require.True(t, ok)
	assert.NotZero(t, goals.size.Width)
	assert.NotZero(t, goals.size.Height)
	send(m, "g")
	drain(m, send(m, "p"))
	goal, ok := m.page().(*titled)
	require.True(t, ok)
	assert.Equal(t, goals.size, goal.size)
}

func TestGoToPOpensTheParentOfWhatIsShown(t *testing.T) {
	m := goToModel(&titled{title: "Task t1", parent: "g1"})
	send(m, "g")
	drain(m, send(m, "p"))
	assert.Equal(t, "Goal g1", m.page().Title())
}

func TestGoToPDoesNothingWithoutAParent(t *testing.T) {
	m := goToModel(&titled{title: "Goal g1"})
	send(m, "g")
	drain(m, send(m, "p"))
	assert.Equal(t, "Goal g1", m.page().Title())
	assert.Len(t, m.pages, 1)
}

func TestGoToPOpensTheParentOfTheFocusedPanel(t *testing.T) {
	m := goToModel(&titled{title: "Task t1"})
	_, _ = m.Update(common.ShowPanelMsg{Page: &titled{title: "Diff t1", parent: "g1"}})
	send(m, "g")
	drain(m, send(m, "p"))
	assert.Equal(t, "Goal g1", m.page().Title())
	assert.False(t, m.panelOpen(), "opening a page closes the panel")
}
