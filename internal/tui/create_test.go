package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// createPage is the smallest caller of the create flow: it holds a title form from the start, asks the frame to
// create on submit, and selects what the frame says was created.
type createPage struct {
	testPage
	form *form.Model
	sel  string
}

func (p *createPage) Capturing() bool { return p.form.Focused() }

func (p *createPage) View() string { return p.form.View() }

func (p *createPage) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case work.Created:
		p.sel = msg.ID
	case form.Submitted:
		return p, func() tea.Msg {
			return work.CreateMsg{Req: api.NewWorkRequest{Title: msg.Values["title"], Parent: "g1"}}
		}
	}
	cmd := p.form.Update(msg)
	return p, cmd
}

func newCreatePage() *createPage {
	return &createPage{form: form.New("new", field.NewInput(tuitest.PlainTheme(), field.Options{Name: "title"}))}
}

// run starts the frame on the page, types the title and sends the form; it returns once the confirm is up.
func run(t *testing.T, fake *tuitest.FakeWork) (*teatest.TestModel, *createPage) {
	t.Helper()
	p := newCreatePage()
	tm := teatest.NewTestModel(t, New(Options{Root: root(p), Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 20))
	for _, r := range "my task" {
		tm.Send(tuitest.Key(r))
	}
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("utena work new 'my task' --parent g1"))
	return tm, p
}

func finish(t *testing.T, tm *teatest.TestModel) *Model {
	t.Helper()
	tm.Send(tea.QuitMsg{})
	m, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	return m
}

func TestYesCreatesTheItemReadsTheListAgainAndSelectsIt(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	tm, p := run(t, fake)
	assert.Empty(t, slices.DeleteFunc(fake.Calls(), func(c string) bool { return c == "whoami" || c == "list" }), "nothing is created before yes")
	tm.Send(tuitest.Key('y'))
	require.Eventually(t, func() bool {
		c := fake.Calls()
		return slices.Contains(c, "new my task") && c[len(c)-1] == "list"
	}, 2*time.Second, 10*time.Millisecond)
	m := finish(t, tm)
	assert.Equal(t, "ut-new", p.sel)
	assert.Equal(t, "ut-new", m.work.Items()[0].ID)
}

func TestNoAndEscReturnWithoutCreating(t *testing.T) {
	for _, k := range []rune{'n', tea.KeyEscape} {
		fake := tuitest.NewFakeWork(api.WorkListResponse{})
		tm, _ := run(t, fake)
		tm.Send(tuitest.Key(k))
		m := finish(t, tm)
		assert.Empty(t, m.overlays)
		assert.NotContains(t, strings.Join(fake.Calls(), ","), "new")
	}
}

func TestARefusedCreateShowsAToastAndSelectsNothing(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	fake.NewErr = errors.New("refused")
	tm, p := run(t, fake)
	tm.Send(tuitest.Key('y'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Could not create the item: refused"))
	m := finish(t, tm)
	assert.Empty(t, p.sel)
	assert.Contains(t, ansi.Strip(m.render()), "Could not create the item: refused")
}

func TestCommandQuotesOnlyWhatNeedsIt(t *testing.T) {
	got := work.Command(api.NewWorkRequest{Title: "it's a title", Project: "ut", Tags: []string{"x"}, Description: "two words"})
	assert.Equal(t, "utena work new 'it'\\''s a title' --project ut --tag x --description 'two words'", got)
}
