package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

func drive(m *tuiModel, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			drive(m, c)
		}
		return
	}
	_, next := m.Update(msg)
	drive(m, next)
}

func openSignOff(t *testing.T, f *tuiFake, w, h int) *tuiModel {
	t.Helper()
	m := newTestModel(f, tuiOptions{}, w, h)
	drive(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	require.Equal(t, "ut-p3.1", m.item.wait.id)
	return m
}

func typeLine(m *tuiModel, s string) {
	for _, r := range s {
		if r == ' ' {
			press(m, "space")
			continue
		}
		press(m, string(r))
	}
}

func toConfirm(m *tuiModel, choice, text string) {
	press(m, choice)
	if text != "" {
		typeLine(m, text)
	}
	if text != "" || choice == "a" {
		press(m, "enter")
	}
}

func closedGate(id, answer, text, by string) api.WorkShowResponse {
	it := api.WorkItem{ID: id, Title: "Find the login server from the server address?", Type: "task", Status: "closed", ClosedAt: ago(30 * time.Second)}
	switch answer {
	case "approved":
		// What work approve writes.
		it.CloseReason = "approved by " + by
		if text != "" {
			it.CloseReason += ": " + text
		}
	case "changes":
		// A send-back closes nothing: the task is open and no longer marked done.
		it.Status, it.ClosedAt = "open", nil
	}
	return api.WorkShowResponse{Item: it}
}

func openGate(id string) api.WorkShowResponse {
	return api.WorkShowResponse{Item: api.WorkItem{ID: id, Type: "task", Status: "open", Done: true}}
}

func withoutGate(f *tuiFake, id string) {
	list := tuiFixture()
	dropTask(&list, id)
	f.list = list
}

func TestTUIAnswer_EachKeyPathMakesTheExactCall(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		key, text, answer, want string
	}{
		{"a", "", "approved", ""},
		{"a", "fine as it is", "approved", "fine as it is"},
		{"c", "merge the bypass lists", "changes", "merge the bypass lists"},
	} {
		f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) {
			return closedGate(id, tc.answer, tc.want, "owner"), nil
		}}
		m := openSignOff(t, f, 120, 35)
		toConfirm(m, tc.key, tc.text)
		require.Equal(t, ansConfirm, m.item.ans.mode, tc.key)
		assert.Empty(t, f.answers)
		drive(m, press(m, "y"))
		assert.Equal(t, [][3]string{{"ut-p3.1", tc.answer, tc.want}}, f.answers, tc.key)
		assert.Equal(t, ansDone, m.item.ans.mode, tc.key)
	}
}

func TestTUIAnswer_ABlankLineIsRefusedForCWithNoCall(t *testing.T) {
	t.Parallel()

	for _, choice := range []string{"c"} {
		f := &tuiFake{list: tuiFixture()}
		m := openSignOff(t, f, 120, 35)
		press(m, choice)
		press(m, "enter")
		assert.Equal(t, ansText, m.item.ans.mode)
		viewHas(t, plain(m), "Write a line first")
		typeLine(m, "   ")
		press(m, "enter")
		assert.Equal(t, ansText, m.item.ans.mode)
		viewHas(t, plain(m), "Write a line first")
		assert.Empty(t, f.answers)
	}
}

func TestTUIAnswer_APastedLineBreakIsKeptOtherControlCharactersAreDroppedAndThereIsNoCap(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) { return closedGate(id, "changes", "x", "owner"), nil }}
	m := openSignOff(t, f, 120, 35)
	press(m, "c")
	m.Update(tea.PasteMsg{Content: "one\r\ntwo\nthree\rfour\x1b[2J\x07\xe2\x80\xae end"})
	assert.Equal(t, "one\ntwo\nthree\nfour[2J end", m.item.ans.text)
	long := strings.Repeat("é", 2000)
	m.Update(tea.PasteMsg{Content: "\n" + long})
	assert.Equal(t, 2000, utf8.RuneCountInString(strings.TrimPrefix(m.item.ans.text, "one\ntwo\nthree\nfour[2J end\n")), "no length limit")
	typeLine(m, "more")
	assert.True(t, strings.HasSuffix(m.item.ans.text, long+"more"))
	press(m, "enter")
	drive(m, press(m, "y"))
	require.Len(t, f.answers, 1)
	assert.Equal(t, "one\ntwo\nthree\nfour[2J end\n"+long+"more", f.answers[0][2], "sent whole, with its line breaks")
	assert.NotContains(t, f.answers[0][2], "\r")
	assert.NotContains(t, f.answers[0][2], "\x1b")
}

func TestTUIAnswer_AMultiLineTextShowsOnItsLinesInTheConfirmAndTheRunsLineIsRunnable(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := openSignOff(t, f, 120, 35)
	press(m, "c")
	m.Update(tea.PasteMsg{Content: "Fix the intro.\nCut section 3."})
	view := plain(m)
	viewHas(t, view, "Fix the intro.↵Cut section 3.")
	press(m, "enter")
	view = plain(m)
	checkShape(t, view, 120, 35)
	viewHas(t, view, "Text   Fix the intro.", "Cut section 3.", "--reason $'Fix the intro.\\nCut section 3.'")
}

func TestTUIAnswer_PasteOutsideThePromptDoesNothing(t *testing.T) {
	t.Parallel()

	m := openSignOff(t, &tuiFake{list: tuiFixture()}, 120, 35)
	m.Update(tea.PasteMsg{Content: "hello"})
	assert.Empty(t, m.item.ans.text)
	assert.Equal(t, ansKeys, m.item.ans.mode)
}

func TestTUIAnswer_TheRunsLineQuotesTheText(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ answer, text, want string }{
		{"approved", "", "utena work approve ut-q1a"},
		{"changes", "merge the bypass lists", "utena work send-back ut-q1a --reason 'merge the bypass lists'"},
		{"changes", "  two  spaces", "utena work send-back ut-q1a --reason '  two  spaces'"},
		{"changes", "it's no", "utena work send-back ut-q1a --reason 'it'\\''s no'"},
		{"changes", "-x --force", "utena work send-back ut-q1a --reason '-x --force'"},
		{"approved", "grüße 日本", "utena work approve ut-q1a --reason 'grüße 日本'"},
		{"changes", "a\nb'c\\d\te", "utena work send-back ut-q1a --reason $'a\\nb\\'c\\\\d\\te'"},
	} {
		assert.Equal(t, tc.want, tuiAnswerCommand("ut-q1a", tc.answer, tc.text))
	}
}

func TestTUIAnswer_EscAtThePromptAndAtTheConfirmSendsNothing(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := openSignOff(t, f, 120, 35)
	press(m, "c")
	typeLine(m, "abc")
	press(m, "esc")
	assert.Equal(t, ansKeys, m.item.ans.mode)
	assert.Equal(t, screenItem, m.screen)
	toConfirm(m, "c", "abc")
	assert.Equal(t, ansConfirm, m.item.ans.mode)
	press(m, "esc")
	assert.Equal(t, ansText, m.item.ans.mode)
	assert.Equal(t, "abc", m.item.ans.text)
	press(m, "enter")
	press(m, "esc")
	press(m, "esc")
	assert.Equal(t, ansKeys, m.item.ans.mode)
	toConfirm(m, "a", "")
	assert.Equal(t, ansConfirm, m.item.ans.mode)
	press(m, "esc")
	assert.Equal(t, ansText, m.item.ans.mode)
	press(m, "esc")
	assert.Equal(t, ansKeys, m.item.ans.mode)
	assert.Empty(t, f.answers)
	press(m, "esc")
	assert.Equal(t, screenNow, m.screen)
}

func TestTUIAnswer_OneYMakesOneCallAndYElsewhereDoesNothing(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) { return closedGate(id, "approved", "", "owner"), nil }}
	m := openSignOff(t, f, 120, 35)
	press(m, "y")
	assert.Empty(t, f.answers)
	press(m, "c")
	press(m, "y")
	assert.Equal(t, "y", m.item.ans.text)
	press(m, "backspace")
	typeLine(m, "ok")
	press(m, "enter")
	first := press(m, "y")
	require.NotNil(t, first)
	assert.Equal(t, ansSending, m.item.ans.mode)
	assert.Nil(t, press(m, "y"))
	assert.Nil(t, press(m, "enter"))
	assert.Equal(t, ansSending, m.item.ans.mode)
	drive(m, first)
	assert.Len(t, f.answers, 1)
	assert.Equal(t, ansDone, m.item.ans.mode)
	assert.Nil(t, press(m, "y"))
	assert.Len(t, f.answers, 1)
}

func TestTUIAnswer_EveryKeyTypesAtThePromptExceptEnterEscAndCtrlC(t *testing.T) {
	t.Parallel()

	m := openSignOff(t, &tuiFake{list: tuiFixture()}, 120, 35)
	press(m, "c")
	for _, k := range []string{"q", "?", "r", "n", "g", "a", "o", "x", "y", "j", "k", "/"} {
		press(m, k)
	}
	assert.Equal(t, "q?rngaoxyjk/", m.item.ans.text)
	assert.Equal(t, screenItem, m.screen)
	assert.False(t, m.help)
	press(m, "backspace")
	assert.Equal(t, "q?rngaoxyjk", m.item.ans.text)
	assert.NotNil(t, press(m, "ctrl+c"))
}

func TestTUIAnswer_TheConfirmIgnoresNavigationKeys(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := openSignOff(t, f, 120, 35)
	toConfirm(m, "a", "")
	for _, k := range []string{"n", "g", "up", "down", "enter", "a", "x", "tab", "pgdown"} {
		press(m, k)
	}
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, ansConfirm, m.item.ans.mode)
	assert.Equal(t, "ut-p3.1", m.item.wait.id)
	assert.Empty(t, f.answers)
	assert.Empty(t, f.reads)
}

type answerCase struct {
	name   string
	err    error
	show   func(id string) (api.WorkShowResponse, error)
	mode   ansMode
	status string
	view   []string
	again  bool
}

func TestTUIAnswer_TheErrorTableRowByRow(t *testing.T) {
	t.Parallel()

	netErr := errors.New("dial tcp 127.0.0.1:1: connect: connection refused")
	cases := []answerCase{
		{
			name: "409 already answered shows the recorded answer and by",
			err:  &api.Error{Status: 409, Message: "the sign-off was reworded: done"},
			show: func(id string) (api.WorkShowResponse, error) {
				return closedGate(id, "approved", "someone else", "person:alice"), nil
			},
			mode: ansDone, status: "Not sent: the sign-off was reworded: done",
			view: []string{"Answered", "approved, by person:alice", "someone else"},
		},
		{
			name: "409 still open and not a sign-off drops the keys",
			err:  &api.Error{Status: 409, Message: "ut-p3.1 is not a sign-off"},
			show: func(id string) (api.WorkShowResponse, error) {
				return api.WorkShowResponse{Item: api.WorkItem{ID: id, Type: "gate", Status: "open"}}, nil
			},
			mode: ansNoAction, status: "Not sent: ut-p3.1 is not a sign-off",
			view: []string{"No answer action for this one in v1"},
		},
		{
			name: "409 still open and a sign-off goes back to the confirm",
			err:  &api.Error{Status: 409, Message: "something else changed"},
			show: func(id string) (api.WorkShowResponse, error) { return openGate(id), nil },
			mode: ansConfirm, status: "Not sent: something else changed", view: []string{"Send this answer?"}, again: true,
		},
		{
			name: "400 goes back to the text",
			err:  &api.Error{Status: 400, Message: "text must be a single line"},
			show: func(id string) (api.WorkShowResponse, error) { return openGate(id), nil },
			mode: ansText, status: "text must be a single line", view: []string{"Request changes: write what to change"},
		},
		{
			name: "404 says it no longer exists",
			err:  &api.Error{Status: 404, Message: "no such item"},
			show: func(id string) (api.WorkShowResponse, error) {
				return api.WorkShowResponse{}, &api.Error{Status: 404, Message: "no such item"}
			},
			mode: ansGone, status: "Not sent: it no longer exists", view: []string{"This no longer waits on you."},
		},
		{
			name: "401 stays at the confirm with the login line",
			err:  &api.Error{Status: 401, Message: "the login has expired: run utena login"},
			show: func(id string) (api.WorkShowResponse, error) { return openGate(id), nil },
			mode: ansConfirm, status: "the login has expired: run utena login", view: []string{"Send this answer?"}, again: true,
		},
		{
			name: "a network error whose re-read finds it closed shows the answered view",
			err:  netErr,
			show: func(id string) (api.WorkShowResponse, error) {
				return closedGate(id, "changes", "merge it", "owner"), nil
			},
			mode: ansDone, view: []string{"changes requested", "merge it"},
		},
		{
			name: "a network error whose re-read finds it open goes back to the confirm",
			err:  netErr,
			show: func(id string) (api.WorkShowResponse, error) { return openGate(id), nil },
			mode: ansConfirm, status: "Not sent or not finished: dial tcp", view: []string{"Send this answer?"}, again: true,
		},
		{
			name: "a failed re-read after a network error goes back to the confirm",
			err:  netErr,
			show: func(id string) (api.WorkShowResponse, error) { return api.WorkShowResponse{}, netErr },
			mode: ansConfirm, status: "Not sent or not finished: dial tcp", view: []string{"Send this answer?"}, again: true,
		},
		{
			name: "a server failure shows its message",
			err:  &api.Error{Status: 500, Message: "close ut-p3.1: dolt is down"},
			show: func(id string) (api.WorkShowResponse, error) { return openGate(id), nil },
			mode: ansConfirm, status: "Not sent or not finished: close ut-p3.1: dolt is down", again: true,
		},
	}
	for _, tc := range cases {
		calls := 0
		f := &tuiFake{list: tuiFixture(), showFn: tc.show}
		f.answerFn = func(string, string, string) error {
			calls++
			if calls == 1 {
				return tc.err
			}
			return nil
		}
		m := openSignOff(t, f, 120, 35)
		toConfirm(m, "c", "merge it")
		showsBefore := len(f.shows)
		drive(m, press(m, "y"))
		assert.Equal(t, tc.mode, m.item.ans.mode, tc.name)
		assert.Len(t, f.shows, showsBefore+1, tc.name+": one re-read")
		view := plain(m)
		if tc.status != "" {
			viewHas(t, view, tc.status)
		}
		viewHas(t, view, tc.view...)
		if tc.again {
			f.showFn = func(id string) (api.WorkShowResponse, error) {
				return closedGate(id, "changes", "merge it", "owner"), nil
			}
			drive(m, press(m, "y"))
			assert.Len(t, f.answers, 2, tc.name)
			assert.Equal(t, ansDone, m.item.ans.mode, tc.name)
		} else {
			assert.Len(t, f.answers, 1, tc.name)
		}
	}
}

func TestTUIAnswer_A404EscGoesToTheList(t *testing.T) {
	t.Parallel()

	f := &tuiFake{
		list: tuiFixture(), answerFn: func(string, string, string) error { return &api.Error{Status: 404, Message: "gone"} },
		showFn: func(string) (api.WorkShowResponse, error) {
			return api.WorkShowResponse{}, &api.Error{Status: 404, Message: "gone"}
		},
	}
	m := openSignOff(t, f, 120, 35)
	toConfirm(m, "a", "")
	drive(m, press(m, "y"))
	require.Equal(t, ansGone, m.item.ans.mode)
	press(m, "esc")
	assert.Equal(t, screenNow, m.screen)
}

func TestTUIAnswer_SuccessShowsTheAnsweredViewAndKeepsItThroughAPoll(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) {
		return closedGate(id, "approved", "merge the bypass lists", "person:ann"), nil
	}}
	m := openSignOff(t, f, 80, 24)
	toConfirm(m, "a", "merge the bypass lists")
	drive(m, press(m, "y"))
	view := plain(m)
	viewHas(t, view, "Answered   approved, by person:ann, just now", "Text       merge the bypass lists",
		"The answer is recorded on the task.", "esc back • r refresh")
	assert.NotContains(t, view, "waiting on you")
	assert.NotContains(t, view, "a approve")
	withoutGate(f, "ut-p3.1")
	shows := len(f.shows)
	drive(m, func() tea.Msg { return tuiTickMsg{gen: m.tickGen} })
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, ansDone, m.item.ans.mode)
	assert.Len(t, f.shows, shows, "the Item's poll stops once the answered view has loaded")
	viewHas(t, plain(m), "Answered   approved, by person:ann")
	viewHas(t, plain(m), "2 to approve")
	press(m, "esc")
	assert.Equal(t, screenNow, m.screen)
	assert.Len(t, m.data.waits, 2)
}

func TestTUIAnswer_AnsweredViewReadsOnceAndUpDownDoNotMove(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	f.showFn = func(id string) (api.WorkShowResponse, error) { return closedGate(id, "approved", "", "owner"), nil }
	taskLink(&f.list, tuiDocLink)
	m := openSignOff(t, f, 120, 35)
	toConfirm(m, "a", "")
	drive(m, press(m, "y"))
	require.Equal(t, ansDone, m.item.ans.mode)
	viewHas(t, plain(m), "Answered   approved")
	cursor := m.now
	press(m, "down")
	press(m, "up")
	press(m, "j")
	assert.Equal(t, cursor, m.now)
	assert.Equal(t, "ut-p3.1", m.item.wait.id)
	assert.Empty(t, f.reads)
	drive(m, press(m, "enter"))
	assert.Equal(t, []string{tuiDocLink}, f.reads)
	assert.Equal(t, screenDoc, m.screen)
	drive(m, press(m, "esc"))
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, ansDone, m.item.ans.mode)
}

func TestTUIAnswer_ThePollKeepsRunningAtTheKeysThePromptAndTheConfirm(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := openSignOff(t, f, 120, 35)
	for _, step := range []func(){func() {}, func() { press(m, "c") }, func() { typeLine(m, "x"); press(m, "enter") }} {
		step()
		shows := len(f.shows)
		tick(m)
		assert.Len(t, f.shows, shows+1)
	}
}

func TestTUIAnswer_TheItemLeavingUnderThePromptOrTheConfirmSendsNothing(t *testing.T) {
	t.Parallel()

	for _, step := range []string{"prompt", "confirm"} {
		for _, answered := range []bool{true, false} {
			f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) {
				if answered {
					return closedGate(id, "approved", "ok", "person:bo"), nil
				}
				return api.WorkShowResponse{Item: api.WorkItem{ID: id, Status: "open", Type: "gate"}}, nil
			}}
			m := openSignOff(t, f, 120, 35)
			press(m, "c")
			if step == "confirm" {
				typeLine(m, "abc")
				press(m, "enter")
			}
			withoutGate(f, "ut-p3.1")
			drive(m, func() tea.Msg { return tuiTickMsg{gen: m.tickGen} })
			assert.Empty(t, f.answers)
			assert.Equal(t, screenItem, m.screen, step)
			if answered {
				assert.Equal(t, ansDone, m.item.ans.mode)
				viewHas(t, plain(m), "approved", "ok")
			} else {
				assert.Equal(t, ansGone, m.item.ans.mode)
				viewHas(t, plain(m), "This no longer waits on you.")
				press(m, "esc")
				assert.Equal(t, screenNow, m.screen)
			}
		}
	}
}

func TestTUIAnswer_AnAnswerThatArrivesAfterTheListDroppedTheQuestionStillWins(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) { return closedGate(id, "approved", "", "owner"), nil }}
	m := openSignOff(t, f, 120, 35)
	toConfirm(m, "a", "")
	send := press(m, "y")
	withoutGate(f, "ut-p3.1")
	drive(m, func() tea.Msg { return tuiTickMsg{gen: m.tickGen} })
	assert.Equal(t, ansSending, m.item.ans.mode)
	assert.Equal(t, screenItem, m.screen)
	drive(m, send)
	assert.Equal(t, ansDone, m.item.ans.mode)
}

func TestTUIAnswer_ASignOffClosedWithoutAnAnswerSaysSo(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) {
		r := closedGate(id, "", "", "")
		r.Item.CloseReason = "done elsewhere"
		return r, nil
	}}
	m := openSignOff(t, f, 80, 24)
	press(m, "c")
	withoutGate(f, "ut-p3.1")
	drive(m, func() tea.Msg { return tuiTickMsg{gen: m.tickGen} })
	view := plain(m)
	viewHas(t, view, "Closed without a recorded answer", "Reason     done elsewhere")
	assert.NotContains(t, view, "a approve")
	assert.Equal(t, ansDone, m.item.ans.mode)
}

func TestTUIAnswer_NoAnswerKeysOnWhatIsNotASignOff(t *testing.T) {
	t.Parallel()

	plainWait := tuiFixture()
	plainWait.WaitingOn = append(plainWait.WaitingOn, api.WorkItem{ID: "ut-gx", Title: "Keep it?", Type: "gate", Status: "open", AwaitType: "human", CreatedAt: ago(time.Hour)})
	owner := tuiFixture()
	for i := range owner.Items {
		if owner.Items[i].ID == "ut-p5.1" {
			owner.Items[i].Tags = []string{"owner"}
		}
	}
	for name, tc := range map[string]struct {
		list api.WorkListResponse
		id   string
	}{
		"plain wait":   {plainWait, "ut-gx"},
		"blocked task": {tuiFixture(), "ut-p4.1"},
		"owner task":   {owner, "ut-p5.1"},
	} {
		f := &tuiFake{list: tc.list}
		m := newTestModel(f, tuiOptions{}, 120, 35)
		i := slicesIndexWait(m.visWaits(), tc.id)
		require.GreaterOrEqual(t, i, 0, name)
		drive(m, m.openItem(i, screenNow))
		require.Equal(t, tc.id, m.item.wait.id, name)
		assert.NotContains(t, plain(m), "YOUR ANSWER", name)
		for _, k := range []string{"a", "c", "x", "y"} {
			press(m, k)
		}
		assert.Equal(t, ansKeys, m.item.ans.mode, name)
		assert.Empty(t, f.answers, name)
		assert.NotContains(t, plain(m), "a approve", name)
	}
}

func slicesIndexWait(ws []tuiWait, id string) int {
	for i, w := range ws {
		if w.id == id {
			return i
		}
	}
	return -1
}

func TestTUIAnswer_TheItemHasOneTrueStatusLineAndNoWhySection(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{80, 24}, {120, 35}} {
		m := openSignOff(t, &tuiFake{list: tuiFixture()}, size[0], size[1])
		view := plain(m)
		assert.Contains(t, view, "You approve this · Login discovery · waiting 5 h · ut-p3.1")
		assert.NotContains(t, view, "Status")
		assert.NotContains(t, view, "WHY IT IS HERE")
		assert.NotContains(t, view, "waiting on you", "one signal: the kind pill, not a second pill")
	}
}

func TestTUIItem_TheLastLineNamesMyPartTheGoalTheAgeAndTheIDOnce(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 80, 30)
	settle(m, m.openItem(slicesIndexWait(m.visWaits(), "ut-p4.1"), screenNow))
	require.Equal(t, "ut-p4.1", m.item.wait.id)
	view := plain(m)
	assert.Contains(t, view, "Paused · Retry queue for outbound mail · open 12 m · ut-p4.1")
	assert.Equal(t, 1, strings.Count(view, "Retry queue for outbound mail"), "the goal is named once")
	assert.NotContains(t, view, "CONTEXT")
}

func TestTUIAnswer_EnterAtThePromptGoesOnAndNeverReads(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	taskLink(&f.list, tuiDocLink)
	m := openSignOff(t, f, 120, 35)
	press(m, "a")
	typeLine(m, "fine")
	drive(m, press(m, "enter"))
	assert.Equal(t, ansConfirm, m.item.ans.mode)
	assert.Equal(t, screenItem, m.screen)
	drive(m, press(m, "enter"))
	assert.Equal(t, ansConfirm, m.item.ans.mode)
	assert.Empty(t, f.reads)
	assert.Empty(t, f.answers)
}

func TestTUIAnswer_TheViewersEscAfterAnAnswerElsewhereShowsTheAnsweredView(t *testing.T) {
	t.Parallel()

	for _, answered := range []bool{true, false} {
		f := docFake(tuiDocSample)
		taskLink(&f.list, tuiDocLink)
		f.showFn = func(id string) (api.WorkShowResponse, error) {
			if answered {
				return closedGate(id, "approved", "no", "person:ann"), nil
			}
			return api.WorkShowResponse{Item: api.WorkItem{ID: id, Status: "open"}}, nil
		}
		m := openSignOff(t, f, 120, 35)
		drive(m, press(m, "enter"))
		require.Equal(t, screenDoc, m.screen)
		withoutGate(f, "ut-p3.1")
		tick(m)
		assert.Equal(t, screenDoc, m.screen)
		drive(m, press(m, "esc"))
		if answered {
			assert.Equal(t, screenItem, m.screen)
			assert.Equal(t, ansDone, m.item.ans.mode)
			viewHas(t, plain(m), "Answered   approved, by person:ann", "Text       no")
		} else {
			assert.Equal(t, screenNow, m.screen)
			viewHas(t, plain(m), "that item no longer waits on you")
		}
	}
}

func TestTUIAnswer_ApproveAndSendBackFromTheDocReaderAreRecognisedByTheItemsState(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		key, text, want string
		show            func(id string) api.WorkShowResponse
	}{
		{"a", "fine", "Answered   approved, by person:ann", func(id string) api.WorkShowResponse { return closedGate(id, "approved", "fine", "person:ann") }},
		{"c", "redo it", "Answered   changes requested", func(id string) api.WorkShowResponse { return closedGate(id, "changes", "", "") }},
	} {
		f := docFake(tuiDocSample)
		taskLink(&f.list, tuiDocLink)
		f.showFn = func(id string) (api.WorkShowResponse, error) { return tc.show(id), nil }
		m := openSignOff(t, f, 120, 35)
		drive(m, press(m, "enter"))
		require.Equal(t, screenDoc, m.screen, tc.key)
		press(m, "esc")
		toConfirm(m, tc.key, tc.text)
		m.item.ans.fromDoc = true
		drive(m, press(m, "y"))
		assert.Len(t, f.answers, 1, tc.key)
		assert.Equal(t, ansDone, m.item.ans.mode, tc.key)
		viewHas(t, plain(m), tc.want, "Text       "+tc.text)
		assert.NotContains(t, plain(m), "Not sent or not finished", tc.key)
	}
}

func TestTUIAnswer_TheAnsweredViewReadsTheRealApprovalReason(t *testing.T) {
	t.Parallel()

	got := tuiAnswerOf(api.WorkItem{CloseReason: "approved by person:ann: looks right"})
	require.NotNil(t, got)
	assert.Equal(t, tuiAnswerRecord{Answer: "approved", Text: "looks right", By: "person:ann"}, *got)
	got = tuiAnswerOf(api.WorkItem{CloseReason: "approved by ws.impl"})
	require.NotNil(t, got)
	assert.Equal(t, tuiAnswerRecord{Answer: "approved", By: "ws.impl"}, *got)
	assert.Nil(t, tuiAnswerOf(api.WorkItem{CloseReason: "done elsewhere"}))
}

func TestTUIAnswer_HelpListsTheAnswerKeysOnASignOffOnly(t *testing.T) {
	t.Parallel()

	m := openSignOff(t, &tuiFake{list: tuiFixture()}, 120, 35)
	press(m, "?")
	viewHas(t, plain(m), "open the goal", "request changes", "send, at the confirm")
	m2 := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 120, 35)
	drive(m2, m2.openItem(slicesIndexWait(m2.data.waits, "ut-p4.1"), screenNow))
	press(m2, "?")
	assert.NotContains(t, plain(m2), "request changes")
}

func TestTUIAnswer_TheHintsDropWholeItemsInOrder(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	setTaskLink(f, tuiDocLink)
	for _, tc := range []struct {
		w    int
		want string
	}{
		{120, " a approve • c changes • o goal • ⏎ read • Y copy • ↑↓ next • esc back"},
		{65, " a approve • c changes • o goal • ⏎ read • ↑↓ next • esc back"},
		{61, " a approve • c changes • o goal • ⏎ read • ↑↓ next • esc back"},
	} {
		m := openSignOff(t, f, tc.w, 24)
		lines := strings.Split(plain(m), "\n")
		assert.Equal(t, strings.TrimRight(tc.want, " "), strings.TrimRight(lines[len(lines)-1], " "), fmt.Sprint(tc.w))
	}
	assert.Equal(t, 61, len([]rune(" a approve • c changes • o goal • ⏎ read • ↑↓ next • esc back")))
}

func TestTUIAnswer_TheConfirmFitsEverySizeEvenWithAFiveHundredCharacterText(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("merge the lists ", 40)[:500]
	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		f := &tuiFake{list: tuiFixture()}
		m := openSignOff(t, f, w, h)
		press(m, "c")
		m.Update(tea.PasteMsg{Content: long})
		press(m, "enter")
		view := plain(m)
		checkShape(t, view, w, h)
		viewHas(t, view, "Send this answer?", "Approving closes the task", "y send   esc back", "y send the answer • esc back")
		golden(t, fmt.Sprintf("tui_answer_long_%dx%d", w, h), view)
	}
}

func TestTUIAnswer_GoldensForEveryStateAtThreeSizes(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		states := map[string]func(m *tuiModel, f *tuiFake){
			"keys":   func(*tuiModel, *tuiFake) {},
			"prompt": func(m *tuiModel, _ *tuiFake) { press(m, "c"); typeLine(m, "merge the bypass lists") },
			"confirm": func(m *tuiModel, _ *tuiFake) {
				toConfirm(m, "c", "merge the bypass lists")
			},
			"approve": func(m *tuiModel, _ *tuiFake) { toConfirm(m, "a", "") },
			"answered": func(m *tuiModel, f *tuiFake) {
				f.showFn = func(id string) (api.WorkShowResponse, error) {
					return closedGate(id, "changes", "merge the bypass lists", "owner"), nil
				}
				toConfirm(m, "c", "merge the bypass lists")
				drive(m, press(m, "y"))
			},
			"error": func(m *tuiModel, f *tuiFake) {
				f.answerFn = func(string, string, string) error {
					return &api.Error{Status: 500, Message: "close ut-p3.1: the work server is down"}
				}
				f.showFn = func(id string) (api.WorkShowResponse, error) { return openGate(id), nil }
				toConfirm(m, "c", "merge the bypass lists")
				drive(m, press(m, "y"))
			},
			"gone": func(m *tuiModel, f *tuiFake) {
				press(m, "c")
				f.showFn = func(id string) (api.WorkShowResponse, error) { return openGate(id), nil }
				withoutGate(f, "ut-p3.1")
				drive(m, func() tea.Msg { return tuiTickMsg{gen: m.tickGen} })
			},
		}
		for name, setup := range states {
			f := &tuiFake{list: tuiFixture()}
			m := openSignOff(t, f, w, h)
			setup(m, f)
			view := plain(m)
			checkShape(t, view, w, h)
			golden(t, fmt.Sprintf("tui_answer_%s_%dx%d", name, w, h), view)
		}
	}
}

func TestTUIAnswer_NoColorKeepsTheAnswerWordsAndHasNoEscapeCodes(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{noColor: true}, 80, 24)
	drive(m, press(m, "enter"))
	toConfirm(m, "c", "merge it")
	assert.NotContains(t, m.View().Content, "\x1b[")
	viewHas(t, plain(m), "Send this answer?", "changes requested")
}

func waitingGoalList() api.WorkListResponse {
	task := func(id, title string, after ...string) api.WorkItem {
		return api.WorkItem{ID: id, Title: title, Type: "task", Status: "open", Parent: "ut-o", After: after, CreatedAt: ago(time.Hour)}
	}
	return api.WorkListResponse{Items: []api.WorkItem{
		{ID: "ut-o", Title: "A Goal", Type: "goal", Status: "open"},
		task("ut-o.1", "Third", "ut-o.2"), task("ut-o.2", "Second", "ut-o.3"), task("ut-o.3", "First"),
	}}
}

// openGoalTask opens the i-th task of the Goal page of waitingGoalList (First, Second, Third).
func openGoalTask(t *testing.T, f *tuiFake, w, h, i int) *tuiModel {
	t.Helper()
	m := newTestModel(f, tuiOptions{}, w, h)
	press(m, "g")
	press(m, "enter")
	for range i {
		press(m, "down")
	}
	settle(m, press(m, "enter"))
	require.Equal(t, screenItem, m.screen)
	return m
}

func TestTUIItem_WaitingOnNamesAnOpenDependencyAndIsAbsentWithNone(t *testing.T) {
	t.Parallel()

	second := openGoalTask(t, &tuiFake{list: waitingGoalList()}, 80, 24, 1)
	require.Equal(t, "ut-o.2", second.item.wait.id)
	viewHas(t, plain(second), "⊘ First")
	assert.NotContains(t, plain(second), tuiWaitsLegend)

	first := openGoalTask(t, &tuiFake{list: waitingGoalList()}, 80, 24, 0)
	require.Equal(t, "ut-o.3", first.item.wait.id)
	view := plain(first)
	assert.NotContains(t, view, "⊘")
	assert.NotContains(t, view, tuiWaitsLegend)

	// A dependency that is not in the loaded list is not named.
	list := waitingGoalList()
	list.Items = slices.DeleteFunc(list.Items, func(it api.WorkItem) bool { return it.ID == "ut-o.3" })
	gone := openGoalTask(t, &tuiFake{list: list}, 80, 24, 0)
	assert.NotContains(t, plain(gone), "⊘ ")
}

func TestTUIItem_OOpensTheGoalAndEscReturnsToWhereItCameFrom(t *testing.T) {
	t.Parallel()

	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 120, 35)
	settle(m, m.openItem(slicesIndexWait(m.visWaits(), "ut-p4.1"), screenNow))
	require.Equal(t, screenItem, m.screen)
	settle(m, press(m, "o"))
	assert.Equal(t, screenGoal, m.screen)
	assert.Equal(t, "ut-p4", m.goalItem.wait.id)
	press(m, "esc")
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, "ut-p4.1", m.item.wait.id)
	press(m, "esc")
	assert.Equal(t, screenNow, m.screen)

	g := openGoalTask(t, &tuiFake{list: waitingGoalList()}, 120, 35, 1)
	settle(g, press(g, "o"))
	assert.Equal(t, screenGoal, g.screen)
	assert.Equal(t, "ut-o", g.goalItem.wait.id)
	press(g, "esc")
	assert.Equal(t, screenItem, g.screen)
	assert.Equal(t, "ut-o.2", g.item.wait.id)
	press(g, "esc")
	assert.Equal(t, screenGoal, g.screen)
	press(g, "esc")
	assert.Equal(t, screenGoals, g.screen)
}

func TestTUIAnswer_OIsNoLongerAnApprovalWithANote(t *testing.T) {
	t.Parallel()

	f := &tuiFake{list: tuiFixture()}
	m := openSignOff(t, f, 120, 35)
	press(m, "o")
	assert.Equal(t, ansKeys, m.item.ans.mode)
	assert.Equal(t, screenGoal, m.screen)
	assert.Empty(t, f.answers)
}

func TestTUIAnswer_ApproveTakesAnOptionalNoteAfterA(t *testing.T) {
	t.Parallel()

	m := openSignOff(t, &tuiFake{list: tuiFixture()}, 120, 35)
	press(m, "a")
	require.Equal(t, ansText, m.item.ans.mode)
	press(m, "enter")
	require.Equal(t, ansConfirm, m.item.ans.mode)
	view := plain(m)
	viewHas(t, view, "utena work approve ut-p3.1")
	assert.NotContains(t, view, "--reason")
	press(m, "esc")
	require.Equal(t, ansText, m.item.ans.mode)
	typeLine(m, "fine")
	press(m, "enter")
	require.Equal(t, ansConfirm, m.item.ans.mode)
	viewHas(t, plain(m), "utena work approve ut-p3.1 --reason 'fine'")
}

func TestTUIItem_GoldensForAToDoAndAWaitingTask(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 35}, {80, 24}, {60, 14}} {
		w, h := size[0], size[1]
		list := tuiFixture()
		list.WaitingOn = append(list.WaitingOn, api.WorkItem{ID: "ut-gx", Title: "Find the login server from the server address?", Type: "gate", Status: "open", AwaitType: "human", CreatedAt: ago(5 * time.Hour)})
		m := newTestModel(&tuiFake{list: list}, tuiOptions{}, w, h)
		settle(m, m.openItem(slicesIndexWait(m.visWaits(), "ut-gx"), screenNow))
		require.Equal(t, "ut-gx", m.item.wait.id)
		view := plain(m)
		checkShape(t, view, w, h)
		assert.NotContains(t, view, "YOUR ANSWER")
		golden(t, fmt.Sprintf("tui_item_todo_%dx%d", w, h), view)

		waiting := openGoalTask(t, &tuiFake{list: waitingGoalList()}, w, h, 1)
		view = plain(waiting)
		checkShape(t, view, w, h)
		golden(t, fmt.Sprintf("tui_item_waiting_%dx%d", w, h), view)
	}
}
