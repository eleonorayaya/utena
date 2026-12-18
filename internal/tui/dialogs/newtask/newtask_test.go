package newtask_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/dialogs/newtask"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	tab   = tea.KeyPressMsg{Code: tea.KeyTab}
	send  = tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
)

var open = []api.WorkItem{{ID: "t1", Title: "First"}, {ID: "t2", Title: "Second"}, {ID: "t3", Title: "Third"}}

func feed(msgs ...tea.Msg) (common.Overlay, tea.Cmd) {
	return feedWith(nil, msgs...)
}

func feedWith(tasks []api.WorkItem, msgs ...tea.Msg) (common.Overlay, tea.Cmd) {
	o := newtask.New(tuitest.PlainTheme(), "g1", tasks)
	var cmd tea.Cmd
	for _, m := range msgs {
		o, cmd = o.Update(m)
	}
	return o, cmd
}

func typed(s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, tuitest.Key(r))
	}
	return out
}

func messages(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	if b, ok := cmd().(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, messages(c)...)
		}
		return out
	}
	return []tea.Msg{cmd()}
}

func TestSendingMakesACreateRequestForATaskInTheGoal(t *testing.T) {
	msgs := append(typed(" New one "), tab)
	msgs = append(msgs, typed("Why")...)
	msgs = append(msgs, tab)
	msgs = append(msgs, typed("Done")...)
	msgs = append(msgs, send)
	_, cmd := feed(msgs...)
	assert.Contains(t, messages(cmd), work.CreateMsg{Req: api.NewWorkRequest{Title: "New one", Parent: "g1", Description: "Why", Acceptance: "Done"}})
}

func TestOnlyTheTitleIsRequired(t *testing.T) {
	_, cmd := feed(append(typed("x"), enter)...)
	assert.Contains(t, messages(cmd), work.CreateMsg{Req: api.NewWorkRequest{Title: "x", Parent: "g1"}})
}

func TestAnEmptyTitleIsRefusedInPlaceAndSendsNothing(t *testing.T) {
	o, cmd := feed(enter)
	assert.Empty(t, messages(cmd))
	assert.Contains(t, ansi.Strip(o.View(tuitest.PlainTheme())), "the title is empty")
}

func TestTheGoalsOpenTasksAreOfferedAsBlockedByAndNothingElse(t *testing.T) {
	o, _ := feedWith(open, tab)
	v := ansi.Strip(o.View(tuitest.PlainTheme()))
	assert.Contains(t, v, "Blocked by")
	assert.Regexp(t, `\[ \] First\n.*\[ \] Second\n.*\[ \] Third`, v)
	assert.Less(t, strings.Index(v, "Title"), strings.Index(v, "Blocked by"))
	assert.Less(t, strings.Index(v, "Blocked by"), strings.Index(v, "Description"))
}

func TestWithoutOpenTasksThereIsNoBlockedByField(t *testing.T) {
	o, _ := feed()
	assert.NotContains(t, ansi.Strip(o.View(tuitest.PlainTheme())), "Blocked by")
}

func TestPickedTasksAreSentAsAfterAndNoneIsNoAfter(t *testing.T) {
	down := tea.KeyPressMsg{Code: tea.KeyDown}
	space := tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	msgs := append(typed("x"), tab, space, down, down, space, space, space, enter)
	o, cmd := feedWith(open, msgs...)
	assert.Contains(t, messages(cmd), work.CreateMsg{Req: api.NewWorkRequest{Title: "x", Parent: "g1", After: []string{"t1", "t3"}}})
	_ = o
	_, cmd = feedWith(open, append(typed("x"), enter)...)
	assert.Contains(t, messages(cmd), work.CreateMsg{Req: api.NewWorkRequest{Title: "x", Parent: "g1"}})
}
