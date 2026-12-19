package tui

import (
	"errors"
	"slices"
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
	"github.com/eleonorayaya/utena/internal/tui/dialogs/dialog"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// createPage is the smallest caller of the create flow: n opens a dialog with a title form, whose values it
// sends as a create request; it selects what the frame says was created.
type createPage struct {
	testPage
	sel   string
	heard chan struct{} // gets a value for each p the page itself receives; keys go to an open dialog first
}

func (p *createPage) Update(msg tea.Msg) (common.Page, tea.Cmd) {
	switch msg := msg.(type) {
	case work.Created:
		p.sel = msg.ID
	case tea.KeyPressMsg:
		switch msg.String() {
		case "n":
			return p, func() tea.Msg { return common.ShowMsg{Overlay: newDialog()} }
		case "p":
			select {
			case p.heard <- struct{}{}:
			default:
			}
		}
	}
	return p, nil
}

func newDialog() common.Overlay {
	f := form.New("new", field.NewInput(tuitest.PlainTheme(), field.Options{Name: "title"}))
	return dialog.New("New task", f, func(v map[string]string) tea.Msg {
		return work.CreateMsg{Req: api.NewWorkRequest{Title: v["title"], Parent: "g1"}}
	})
}

// run starts the frame on the page, opens the dialog and types the title; it returns once the dialog shows.
func run(t *testing.T, fake *tuitest.FakeWork) (*teatest.TestModel, *createPage) {
	t.Helper()
	p := &createPage{heard: make(chan struct{}, 1)}
	tm := teatest.NewTestModel(t, New(Options{Root: root(p), Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 20))
	tm.Send(tuitest.Key('n'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("New task"))
	for _, r := range "my task" {
		tm.Send(tuitest.Key(r))
	}
	return tm, p
}

func finish(t *testing.T, tm *teatest.TestModel) *Model {
	t.Helper()
	tm.Send(tea.QuitMsg{})
	m, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)
	require.True(t, ok)
	return m
}

func TestSubmittingTheDialogCreatesTheItemReadsTheListAgainAndSelectsIt(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	tm, p := run(t, fake)
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Eventually(t, func() bool {
		c := fake.Calls()
		i := slices.Index(c, "new my task g1")
		return i >= 0 && slices.Contains(c[i:], "list")
	}, 2*time.Second, 10*time.Millisecond)
	// The dialog closes on a message of its own, unordered with the create and the read: wait until a key reaches
	// the page, which it does only once the dialog is gone.
	require.Eventually(t, func() bool {
		tm.Send(tuitest.Key('p'))
		select {
		case <-p.heard:
			return true
		case <-time.After(50 * time.Millisecond):
			return false
		}
	}, 2*time.Second, 10*time.Millisecond)
	m := finish(t, tm)
	assert.Equal(t, "ut-new", p.sel)
	assert.Equal(t, "ut-new", m.stores.Work.Items()[0].ID)
	assert.Empty(t, m.overlays)
}

func TestAPasteIntoTheDialogReachesTheFormAndIsCreated(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	p := &createPage{}
	tm := teatest.NewTestModel(t, New(Options{Root: root(p), Work: fake, NoColor: true}), teatest.WithInitialTermSize(100, 20))
	tm.Send(tuitest.Key('n'))
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("New task"))
	tm.Send(tea.PasteMsg{Content: "pasted title"})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.Eventually(t, func() bool { return slices.Contains(fake.Calls(), "new pasted title g1") }, 2*time.Second, 10*time.Millisecond)
	finish(t, tm)
}

func TestEscClosesTheDialogWithoutCreating(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	m := sized(New(Options{Root: root(&createPage{}), Work: fake, NoColor: true}), 100, 20)
	_, _ = m.Update(common.ShowMsg{Overlay: newDialog()})
	require.Len(t, m.overlays, 1)
	deliver(m, send(m, "esc"))
	require.Len(t, m.overlays, 1, "the first esc leaves insert mode")
	deliver(m, send(m, "esc"))
	assert.Empty(t, m.overlays)
	assert.Empty(t, fake.Calls())
}

func TestARefusedCreateShowsAToastAndSelectsNothing(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	fake.NewErr = errors.New("refused")
	tm, p := run(t, fake)
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	teatest.WaitFor(t, tm.Output(), tuitest.Contains("Could not create the item: refused"))
	m := finish(t, tm)
	assert.Empty(t, p.sel)
	assert.Contains(t, ansi.Strip(m.render()), "Could not create the item: refused")
}

func TestNarrowBClosesTheDialogWhileTheTitleIsEmpty(t *testing.T) {
	fake := tuitest.NewFakeWork(api.WorkListResponse{})
	m := sized(New(Options{Root: root(&createPage{}), Work: fake, NoColor: true}), 46, 20)
	_, _ = m.Update(common.ShowMsg{Overlay: newDialog()})
	assert.Contains(t, ansi.Strip(m.View().Content), "b  cancel")
	deliver(m, send(m, "b"))
	assert.Empty(t, m.overlays)
	assert.Empty(t, fake.Calls())
}
