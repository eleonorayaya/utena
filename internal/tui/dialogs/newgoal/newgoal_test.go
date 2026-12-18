package newgoal_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newgoal"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

// send gives the messages to the dialog one by one and returns it and what the last command sent.
func send(d common.Overlay, msgs ...tea.Msg) (common.Overlay, tea.Cmd) {
	var cmd tea.Cmd
	for _, m := range msgs {
		d, cmd = d.Update(m)
	}
	return d, cmd
}

func typed(s string) (out []tea.Msg) {
	for _, r := range s {
		out = append(out, tuitest.Key(r))
	}
	return out
}

// created runs a command and returns the work.CreateMsg it, or a command inside it, makes.
func created(cmd tea.Cmd) (work.CreateMsg, bool) {
	if cmd == nil {
		return work.CreateMsg{}, false
	}
	switch m := cmd().(type) {
	case work.CreateMsg:
		return m, true
	case tea.BatchMsg:
		for _, c := range m {
			if got, ok := created(c); ok {
				return got, true
			}
		}
	}
	return work.CreateMsg{}, false
}

func TestEnterOnATitleAsksTheFrameToCreateAGoalInTheProjectItStartedOn(t *testing.T) {
	d := newgoal.New(tuitest.PlainTheme(), []string{"other", "ut"}, "other")
	_, cmd := send(d, append(typed("Ship it"), tea.KeyPressMsg{Code: tea.KeyEnter})...)
	got, ok := created(cmd)
	require.True(t, ok)
	assert.Equal(t, api.NewWorkRequest{Title: "Ship it", Project: "other"}, got.Req)
}

func TestAnEmptyTitleIsRefusedInPlace(t *testing.T) {
	d, cmd := send(newgoal.New(tuitest.PlainTheme(), []string{"ut"}, "ut"), tea.KeyPressMsg{Code: tea.KeyEnter})
	_, ok := created(cmd)
	assert.False(t, ok)
	assert.Contains(t, ansi.Strip(d.View(tuitest.PlainTheme())), "a title is needed")
}

func TestWithNoProjectTheDialogRefusesToSendAndSaysWhatToDo(t *testing.T) {
	d, cmd := send(newgoal.New(tuitest.PlainTheme(), nil, ""), append(typed("Ship it"), tea.KeyPressMsg{Code: tea.KeyEnter})...)
	_, ok := created(cmd)
	assert.False(t, ok)
	assert.Contains(t, ansi.Strip(d.View(tuitest.PlainTheme())), "no projects: run utena project new")
}

func TestTheProjectIsAChoiceAmongTheKnownOnesAndLeftRightChangeIt(t *testing.T) {
	var d common.Overlay = newgoal.New(tuitest.PlainTheme(), []string{"other", "ut"}, "ut")
	assert.Contains(t, ansi.Strip(d.View(tuitest.PlainTheme())), "Project")
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	d, _ = send(d, typed("x")...)
	d, _ = send(d, tab, tab, tab, tea.KeyPressMsg{Code: tea.KeyRight})
	_, cmd := send(d, tea.KeyPressMsg{Code: tea.KeyEnter})
	got, ok := created(cmd)
	require.True(t, ok)
	assert.Equal(t, "other", got.Req.Project, "the projects are other, ut: right from ut wraps round")
}

func TestNewGoalGolden(t *testing.T) {
	th := tuitest.Theme()
	var o common.Overlay = newgoal.New(th, []string{"ut", "other"}, "ut")
	h := &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			o, cmd = o.Update(msg)
			return cmd
		},
		Draw: func(t *theme.Theme) string { return o.View(t) },
	}
	tuitest.Golden(t, "title-focused", h, tea.WindowSizeMsg{Width: 60, Height: 30}, tuitest.Key('S'), tuitest.Key('h'), tuitest.Key('i'), tuitest.Key('p'))
}
