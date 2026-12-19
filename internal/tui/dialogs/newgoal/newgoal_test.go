package newgoal_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newgoal"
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

// created runs a command and returns the newgoal.Submitted it, or a command inside it, makes.
func created(cmd tea.Cmd) (newgoal.Submitted, bool) {
	if cmd == nil {
		return newgoal.Submitted{}, false
	}
	switch m := cmd().(type) {
	case newgoal.Submitted:
		return m, true
	case tea.BatchMsg:
		for _, c := range m {
			if got, ok := created(c); ok {
				return got, true
			}
		}
	}
	return newgoal.Submitted{}, false
}

func TestEnterOnATitleAsksTheFrameToCreateAGoalInTheProjectItStartedOn(t *testing.T) {
	d := newgoal.New(tuitest.PlainTheme(), []string{"other", "ut"}, "other")
	_, cmd := send(d, append(typed("Ship it"), tea.KeyPressMsg{Code: tea.KeyEnter})...)
	got, ok := created(cmd)
	require.True(t, ok)
	assert.Equal(t, api.NewWorkRequest{Title: "Ship it", Project: "other"}, got.Req)
	assert.False(t, got.Start, "work is not started unless asked")
}

func TestTheStartWorkChoiceMakesTheSubmissionStartWork(t *testing.T) {
	var d common.Overlay = newgoal.New(tuitest.PlainTheme(), []string{"ut"}, "ut")
	d, _ = send(d, typed("Ship it")...)
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	d, _ = send(d, tab, tab, tab, tab, tea.KeyPressMsg{Code: tea.KeyRight})
	assert.Contains(t, ansi.Strip(d.View(tuitest.PlainTheme())), "Start work")
	_, cmd := send(d, tea.KeyPressMsg{Code: tea.KeyEnter})
	got, ok := created(cmd)
	require.True(t, ok)
	assert.True(t, got.Start)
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

func TestTheFormShowsTheTypedTitleFirstThenTheOtherFieldsThenTheProjectAndTheKeys(t *testing.T) {
	var d common.Overlay = newgoal.New(tuitest.PlainTheme(), []string{"ut", "other"}, "ut")
	d, _ = send(d, tea.WindowSizeMsg{Width: 60, Height: 30})
	d, _ = send(d, typed("Ship")...)
	view := ansi.Strip(d.View(tuitest.PlainTheme()))
	at := func(s string) int { return strings.Index(view, s) }
	assert.True(t, strings.HasPrefix(view, "New goal\n\nTitle  INSERT\n▎ Ship"), view)
	assert.Less(t, at("Title"), at("Description"))
	assert.Less(t, at("Description"), at("Acceptance"))
	assert.Less(t, at("Acceptance"), at("Project"))
	assert.Less(t, at("Project"), at("Start work"))
	assert.Less(t, at("Start work"), at("enter  Create"))
	assert.Contains(t, view, "Project\n  ut")
	assert.True(t, strings.HasSuffix(view, "enter  Create    esc  normal mode"), view)
}

func TestOnlyTheFocusedFieldHasTheBar(t *testing.T) {
	th := tuitest.RoleTheme()
	var d common.Overlay = newgoal.New(th, []string{"ut"}, "ut")
	d, _ = send(d, tea.WindowSizeMsg{Width: 60, Height: 30})
	assert.Equal(t, 1, strings.Count(ansi.Strip(d.View(th)), "▎"))
	assert.Contains(t, d.View(th), th.Fg(theme.RoleBrand).Background(th.Color(theme.RoleBgRaised)).Render("▎"))
}
