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
	require.Equal(t, "ut-g3", m.item.wait.id)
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
		press(m, "enter")
	}
}

func closedGate(id, answer, text, by string) api.WorkShowResponse {
	it := api.WorkItem{ID: id, Title: "Find the login server from the server address?", Type: "gate", Status: "closed", Tags: []string{"sign-off"}, ClosedAt: ago(30 * time.Second)}
	if answer != "" {
		it.Answer = &api.WorkAnswer{Answer: answer, Text: text, By: by}
	}
	return api.WorkShowResponse{Item: it}
}

func openGate(id string) api.WorkShowResponse {
	return api.WorkShowResponse{Item: api.WorkItem{ID: id, Type: "gate", Status: "open", Tags: []string{"sign-off"}}}
}

func withoutGate(f *tuiFake, id string) {
	list := tuiFixture()
	list.WaitingOn = slices.DeleteFunc(list.WaitingOn, func(g api.WorkItem) bool { return g.ID == id })
	f.list = list
}

func TestTUIAnswer_EachKeyPathMakesTheExactCall(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		key, text, answer, want string
	}{
		{"a", "", "approved", ""},
		{"o", "fine as it is", "approved", "fine as it is"},
		{"c", "merge the bypass lists", "changes", "merge the bypass lists"},
		{"x", "not this way", "rejected", "not this way"},
	} {
		f := &tuiFake{list: tuiFixture(), showFn: func(id string) (api.WorkShowResponse, error) {
			return closedGate(id, tc.answer, tc.want, "owner"), nil
		}}
		m := openSignOff(t, f, 120, 35)
		toConfirm(m, tc.key, tc.text)
		require.Equal(t, ansConfirm, m.item.ans.mode, tc.key)
		assert.Empty(t, f.answers)
		drive(m, press(m, "y"))
		assert.Equal(t, [][3]string{{"ut-g3", tc.answer, tc.want}}, f.answers, tc.key)
		assert.Equal(t, ansDone, m.item.ans.mode, tc.key)
	}
}

func TestTUIAnswer_ABlankLineIsRefusedForOCAndXWithNoCall(t *testing.T) {
	t.Parallel()

	for _, choice := range []string{"o", "c", "x"} {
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
	assert.Equal(t, 2000, utf8.RuneCountInString(strings.TrimPrefix(m.item.ans.text, "one\ntwo\nthree\nfour[2J end\n")), "the old 500 character cap is gone")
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
		{"approved", "", "utena work close ut-q1a --answer approved"},
		{"changes", "merge the bypass lists", "utena work close ut-q1a --answer changes --reason 'merge the bypass lists'"},
		{"changes", "  two  spaces", "utena work close ut-q1a --answer changes --reason '  two  spaces'"},
		{"rejected", "it's no", "utena work close ut-q1a --answer rejected --reason 'it'\\''s no'"},
		{"changes", "-x --force", "utena work close ut-q1a --answer changes --reason '-x --force'"},
		{"approved", "grüße 日本", "utena work close ut-q1a --answer approved --reason 'grüße 日本'"},
		{"changes", "a\nb'c\\d\te", "utena work close ut-q1a --answer changes --reason $'a\\nb\\'c\\\\d\\te'"},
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
	assert.Equal(t, "ut-g3", m.item.wait.id)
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
				return closedGate(id, "rejected", "someone else", "person:alice"), nil
			},
			mode: ansDone, status: "Not sent: the sign-off was reworded: done",
			view: []string{"answered", "rejected, by person:alice", "someone else"},
		},
		{
			name: "409 still open and not a sign-off drops the keys",
			err:  &api.Error{Status: 409, Message: "ut-g3 is not a sign-off"},
			show: func(id string) (api.WorkShowResponse, error) {
				return api.WorkShowResponse{Item: api.WorkItem{ID: id, Type: "gate", Status: "open"}}, nil
			},
			mode: ansNoAction, status: "Not sent: ut-g3 is not a sign-off",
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
			mode: ansText, status: "text must be a single line", view: []string{"Request changes: write your answer"},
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
			mode: ansDone, view: []string{"changes requested, by owner", "merge it"},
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
			err:  &api.Error{Status: 500, Message: "close ut-g3: dolt is down"},
			show: func(id string) (api.WorkShowResponse, error) { return openGate(id), nil },
			mode: ansConfirm, status: "Not sent or not finished: close ut-g3: dolt is down", again: true,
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
		return closedGate(id, "changes", "merge the bypass lists", "owner"), nil
	}}
	m := openSignOff(t, f, 80, 24)
	toConfirm(m, "c", "merge the bypass lists")
	drive(m, press(m, "y"))
	view := plain(m)
	viewHas(t, view, "sign-off   answered", "Answered   changes requested, by owner, just now", "Text       merge the bypass lists",
		"The question is closed and the work that waited on it can go on.", "esc back • r refresh")
	assert.NotContains(t, view, "waiting on you")
	assert.NotContains(t, view, "a approve")
	withoutGate(f, "ut-g3")
	shows := len(f.shows)
	drive(m, func() tea.Msg { return tuiTickMsg{gen: m.tickGen} })
	assert.Equal(t, screenItem, m.screen)
	assert.Equal(t, ansDone, m.item.ans.mode)
	assert.Len(t, f.shows, shows, "the Item's poll stops once the answered view has loaded")
	viewHas(t, plain(m), "Answered   changes requested")
	viewHas(t, plain(m), "3 wait on you")
	press(m, "esc")
	assert.Equal(t, screenNow, m.screen)
	assert.Len(t, m.data.waits, 3)
}

func TestTUIAnswer_AnsweredViewReadsOnceAndUpDownDoNotMove(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	f.showFn = func(id string) (api.WorkShowResponse, error) { return closedGate(id, "approved", "", "owner"), nil }
	f.list.WaitingOn[2].AwaitID = tuiDocLink
	m := openSignOff(t, f, 120, 35)
	toConfirm(m, "a", "")
	drive(m, press(m, "y"))
	require.Equal(t, ansDone, m.item.ans.mode)
	viewHas(t, plain(m), "Answered   approved, by owner")
	cursor := m.now
	press(m, "down")
	press(m, "up")
	press(m, "j")
	assert.Equal(t, cursor, m.now)
	assert.Equal(t, "ut-g3", m.item.wait.id)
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
			withoutGate(f, "ut-g3")
			drive(m, func() tea.Msg { return tuiTickMsg{gen: m.tickGen} })
			assert.Empty(t, f.answers)
			assert.Equal(t, screenItem, m.screen, step)
			if answered {
				assert.Equal(t, ansDone, m.item.ans.mode)
				viewHas(t, plain(m), "approved, by person:bo", "ok")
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
	withoutGate(f, "ut-g3")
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
	withoutGate(f, "ut-g3")
	drive(m, func() tea.Msg { return tuiTickMsg{gen: m.tickGen} })
	view := plain(m)
	viewHas(t, view, "Closed without an answer", "Reason     done elsewhere", "sign-off   answered")
	assert.NotContains(t, view, "a approve")
	assert.Equal(t, ansDone, m.item.ans.mode)
}

func TestTUIAnswer_NoAnswerKeysOnWhatIsNotASignOff(t *testing.T) {
	t.Parallel()

	plainWait := tuiFixture()
	plainWait.WaitingOn[2].Tags = nil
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
		"plain wait":   {plainWait, "ut-g3"},
		"blocked task": {tuiFixture(), "ut-p4.1"},
		"owner task":   {owner, "ut-p5.1"},
	} {
		f := &tuiFake{list: tc.list}
		m := newTestModel(f, tuiOptions{}, 120, 35)
		i := slicesIndexWait(m.data.waits, tc.id)
		require.GreaterOrEqual(t, i, 0, name)
		drive(m, m.openItem(i, screenNow))
		require.Equal(t, tc.id, m.item.wait.id, name)
		viewHas(t, plain(m), "No answer action for this one in v1")
		for _, k := range []string{"a", "o", "c", "x", "y"} {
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
		assert.Contains(t, view, "Status")
		assert.Contains(t, view, "Sign-off asked of you")
		assert.NotContains(t, view, "WHY IT IS HERE")
		assert.NotContains(t, view, "waiting on you", "one signal: the kind pill, not a second pill")
	}
}

func TestTUIItem_ContextLabelsArePaddedToTheWidestLabelPlusAGap(t *testing.T) {
	t.Parallel()

	// The blocked task is the fourth row on Now; its time label is "Open for", the widest.
	m := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 80, 30)
	for range 3 {
		press(m, "down")
	}
	settle(m, press(m, "enter"))
	require.Equal(t, "ut-p4.1", m.item.wait.id)
	view := plain(m)
	assert.Contains(t, view, "Open for  ")
	assert.Regexp(t, "(?m)^  Status +Tagged blocked", view)
	assert.Regexp(t, "(?m)^  Goal {6}Retry queue", view)
}

func TestTUIAnswer_EnterAtThePromptGoesOnAndNeverReads(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	f.list.WaitingOn[2].AwaitID = tuiDocLink
	m := openSignOff(t, f, 120, 35)
	press(m, "o")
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
		f.list.WaitingOn[2].AwaitID = tuiDocLink
		f.showFn = func(id string) (api.WorkShowResponse, error) {
			if answered {
				return closedGate(id, "rejected", "no", "owner"), nil
			}
			return closedGate(id, "", "", ""), nil
		}
		m := openSignOff(t, f, 120, 35)
		drive(m, press(m, "enter"))
		require.Equal(t, screenDoc, m.screen)
		withoutGate(f, "ut-g3")
		tick(m)
		assert.Equal(t, screenDoc, m.screen)
		drive(m, press(m, "esc"))
		if answered {
			assert.Equal(t, screenItem, m.screen)
			assert.Equal(t, ansDone, m.item.ans.mode)
			viewHas(t, plain(m), "Answered   rejected, by owner", "Text       no")
		} else {
			assert.Equal(t, screenNow, m.screen)
			viewHas(t, plain(m), "that item no longer waits on you")
		}
	}
}

func TestTUIAnswer_HelpListsTheAnswerKeysOnASignOffOnly(t *testing.T) {
	t.Parallel()

	m := openSignOff(t, &tuiFake{list: tuiFixture()}, 120, 35)
	press(m, "?")
	viewHas(t, plain(m), "approve with a note", "request changes", "reject", "send, at the confirm")
	m2 := newTestModel(&tuiFake{list: tuiFixture()}, tuiOptions{}, 120, 35)
	drive(m2, m2.openItem(slicesIndexWait(m2.data.waits, "ut-p4.1"), screenNow))
	press(m2, "?")
	assert.NotContains(t, plain(m2), "request changes")
}

func TestTUIAnswer_TheHintsDropWholeItemsInOrder(t *testing.T) {
	t.Parallel()

	f := docFake(tuiDocSample)
	f.list.WaitingOn[2].AwaitID = tuiDocLink
	for _, tc := range []struct {
		w    int
		want string
	}{
		{120, " a approve • o with a note • c changes • x reject • ⏎ read • Y copy • ↑↓ next • esc back"},
		{80, " a approve • o with a note • c changes • x reject • ⏎ read • ↑↓ next • esc back"},
		{70, " a approve • o with a note • c changes • x reject • ⏎ read • esc back"},
		{60, " a approve • o with a note • c changes • x reject • esc back"},
	} {
		m := openSignOff(t, f, tc.w, 24)
		lines := strings.Split(plain(m), "\n")
		assert.Equal(t, strings.TrimRight(tc.want, " "), strings.TrimRight(lines[len(lines)-1], " "), fmt.Sprint(tc.w))
	}
	assert.Equal(t, 79, len([]rune(" a approve • o with a note • c changes • x reject • ⏎ read • ↑↓ next • esc back")))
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
		viewHas(t, view, "Send this answer?", "This cannot be undone", "y send   esc back", "y send the answer • esc back")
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
					return &api.Error{Status: 500, Message: "close ut-g3: the work server is down"}
				}
				f.showFn = func(id string) (api.WorkShowResponse, error) { return openGate(id), nil }
				toConfirm(m, "c", "merge the bypass lists")
				drive(m, press(m, "y"))
			},
			"gone": func(m *tuiModel, f *tuiFake) {
				press(m, "c")
				f.showFn = func(id string) (api.WorkShowResponse, error) { return openGate(id), nil }
				withoutGate(f, "ut-g3")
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
