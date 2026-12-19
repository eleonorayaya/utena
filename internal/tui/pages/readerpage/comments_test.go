package readerpage_test

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/field"
	"github.com/eleonorayaya/utena/internal/tui/components/keybar"
	"github.com/eleonorayaya/utena/internal/tui/pages/readerpage"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

const doc = "alpha\nbeta\ngamma\ndelta"

func ptr(n int) *int { return &n }

func thread(n int, from, to int, body string) api.Comment {
	return api.Comment{
		Number: n, Artifact: "a.txt", Version: 1, LineFrom: from, LineTo: to, Author: "ann", Body: body,
		Sent: true, CurVersion: 1, CurFrom: ptr(from), CurTo: ptr(to), CreatedAt: time.Now(),
	}
}

func draft(n, from, to int, body string) api.Comment {
	c := thread(n, from, to, body)
	c.Sent = false
	return c
}

// dialog is the overlay the page last asked the frame to show, sized and ready for keys.
func (r *reader) dialog() common.Overlay {
	for i := len(r.sent) - 1; i >= 0; i-- {
		if show, ok := r.sent[i].(common.ShowMsg); ok {
			o, _ := show.Overlay.Update(tea.WindowSizeMsg{Width: 60, Height: 10})
			r.sent = nil
			return o
		}
	}
	r.t.Fatal("the page opened no dialog")
	return nil
}

func (r *reader) answer(o common.Overlay, msgs ...tea.Msg) {
	for _, m := range msgs {
		var cmd tea.Cmd
		o, cmd = o.Update(m)
		r.run(cmd)
	}
}

func ctrlS() tea.Msg { return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl} }

func enter() tea.Msg { return tea.KeyPressMsg{Code: tea.KeyEnter} }

func typed(s string) []tea.Msg {
	var out []tea.Msg
	for _, c := range s {
		out = append(out, tuitest.Key(c))
	}
	return out
}

func TestVNumbersTheLinesAndTheCursorMovesWithJAndK(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	got := r.text()
	assert.Contains(t, got, "▌ 1  alpha")
	assert.Contains(t, got, " 2  beta")
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('k'))
	got = r.text()
	assert.Contains(t, got, "▌ 2  beta")
	assert.NotContains(t, got, "▌ 1")
}

func (r *reader) keys(msgs ...tea.Msg) {
	for _, m := range msgs {
		r.send(m)
	}
}

func TestCWritesADraftOnTheLineUnderTheCursor(t *testing.T) {
	r, _, fc := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('c'))
	r.keys(append(typed("why"), enter())...)
	assert.Contains(t, fc.Calls(), "add t1 a.txt 1 2-2 why")
	assert.Equal(t, "list t1 a.txt 1", fc.Calls()[len(fc.Calls())-1], "the version is read again")
	assert.Contains(t, r.text(), "draft · not sent")
	assert.Contains(t, r.text(), "why")
}

func TestTheCommentBoxHasTheRealBarCursorAfterTheTypedText(t *testing.T) {
	r, _, _ := openWith(t, 40, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('c'))
	r.keys(typed("ab")...)
	frame, cur := field.ExtractCursor(r.page.View())
	require.NotNil(t, cur)
	assert.Equal(t, tea.CursorBar, cur.Shape)
	assert.NotContains(t, frame, "\x1b_")
	lines := strings.Split(ansi.Strip(frame), "\n")
	require.Less(t, cur.Y, len(lines))
	assert.True(t, strings.HasSuffix(strings.TrimRight(ansi.Cut(lines[cur.Y], 0, cur.X), " "), "│ab"), "the cursor stands after the text: %q", lines[cur.Y])
}

func TestASecondVStartsARangeThatCCommentsOn(t *testing.T) {
	r, _, fc := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('j'))
	got := r.text()
	assert.Contains(t, got, "▌ 2  beta")
	assert.Contains(t, got, "▌ 3  gamma")
	assert.NotContains(t, got, "▌ 4")
	r.send(tuitest.Key('c'))
	r.keys(append(typed("x"), enter())...)
	assert.Contains(t, fc.Calls(), "add t1 a.txt 1 2-3 x")
}

func TestAnEmptyCommentIsNotSent(t *testing.T) {
	r, _, fc := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('c'))
	r.send(enter())
	assert.NotContains(t, strings.Join(fc.Calls(), "\n"), "add")
	assert.Contains(t, r.text(), "the comment is empty")
	r.keys(append(typed("x"), enter())...)
	assert.Contains(t, fc.Calls(), "add t1 a.txt 1 1-1 x")
}

func TestEscEndsTheRangeThenTheModeThenLeavesThePage(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	esc := tea.KeyPressMsg{Code: tea.KeyEscape}
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('j'))
	r.send(esc)
	assert.NotContains(t, r.text(), "▌ 1", "the range is gone")
	assert.Contains(t, r.text(), "▌ 2")
	r.send(esc)
	assert.NotContains(t, r.text(), "▌")
	assert.Empty(t, r.sent)
	r.send(esc)
	assert.Equal(t, []tea.Msg{common.PopMsg{}}, r.sent)
}

func TestUTypedInTheEditorDoesNotOpenTheGoal(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	page, ok := r.page.(*readerpage.Page)
	require.True(t, ok)
	r.page = page.WithParent("g1")
	r.keys(tuitest.Key('v'), tuitest.Key('c'))
	r.keys(typed("u")...)
	assert.NotContains(t, r.sent, common.OpenMsg{Route: "goal", ID: "g1"})
	assert.Contains(t, r.text(), "u")
}

func TestCOpensTheEditorUnderTheLinesWithTheDocumentAroundIt(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 30})
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('c'))
	r.keys(typed("why")...)
	rows := strings.Split(r.text(), "\n")
	at := func(s string) int {
		for i, l := range rows {
			if strings.Contains(l, s) {
				return i
			}
		}
		return -1
	}
	require.NotEqual(t, -1, at("why"))
	assert.Empty(t, r.sent, "no dialog opens")
	assert.Less(t, at("beta"), at("╭"), "the box starts under the line")
	assert.Less(t, at("why"), at("╰"))
	assert.Less(t, at("╰"), at("gamma"), "the lines below stay visible")
	assert.Contains(t, rows[at("alpha")], "alpha")
	assert.True(t, strings.HasPrefix(rows[at("╭")], "     ╭"), "the box is under the text column")
}

func TestShiftEnterStartsANewLineAndEnterSavesBoth(t *testing.T) {
	r, _, fc := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.keys(tuitest.Key('v'), tuitest.Key('c'))
	r.keys(append(typed("one"), tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift})...)
	r.keys(append(typed("two"), enter())...)
	assert.Contains(t, fc.Calls(), "add t1 a.txt 1 1-1 one\ntwo")
	assert.NotContains(t, r.text(), "╭", "the editor is gone once saved")
}

func TestEscCancelsTheEditorWithoutSavingAndKeepsTheMode(t *testing.T) {
	r, _, fc := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.keys(tuitest.Key('v'), tuitest.Key('c'))
	r.keys(typed("nope")...)
	r.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.NotContains(t, r.text(), "╭")
	assert.Contains(t, r.text(), "▌ 1  alpha", "still on the lines")
	assert.Empty(t, r.sent, "esc did not leave the page")
	assert.NotContains(t, strings.Join(fc.Calls(), "\n"), "add")
}

func TestWhileEditingTheKeysGoToTheEditor(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.keys(tuitest.Key('v'), tuitest.Key('c'))
	r.keys(typed("jvd")...)
	assert.Contains(t, r.text(), "▌ 1  alpha", "j did not move the cursor")
	assert.Contains(t, r.text(), "jvd")
}

func TestTheEditorCaptionNamesTheLinesAndTheKeys(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 30})
	r.keys(tuitest.Key('v'), tuitest.Key('c'))
	assert.Contains(t, r.text(), "line 1 · enter comment · esc cancel")
	r.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	r.keys(tuitest.Key('j'), tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('c'))
	got := r.text()
	assert.Contains(t, got, "lines 2-3 · enter comment · esc cancel")
	rows := strings.Split(got, "\n")
	for i, l := range rows {
		if strings.Contains(l, "lines 2-3") {
			assert.Contains(t, rows[i-1], "╰", "the caption is the row under the box")
		}
	}
}

func TestTheCaptionOfAnEditNamesTheDraftsLinesAndOfAReplyNamesTheReply(t *testing.T) {
	r, _, _ := openWith(t, 60, []api.Comment{draft(3, 2, 3, "first")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 30})
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('e'))
	assert.Contains(t, r.text(), "lines 2-3 · enter comment · esc cancel")
}

func TestEEditsTheDraftUnderTheCursor(t *testing.T) {
	r, _, fc := openWith(t, 60, []api.Comment{draft(3, 2, 2, "first")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('e'))
	assert.Empty(t, r.sent, "line 1 has no draft")
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('e'))
	assert.NotContains(t, r.text(), "draft · not sent", "the editor stands in place of the drawn draft")
	r.keys(append(typed("!"), enter())...)
	assert.Contains(t, fc.Calls(), "edit t1 3 first!")
	assert.Contains(t, r.text(), "first!")
}

func TestDNamesTheDraftAndEnterDeletesItWhileEscKeepsIt(t *testing.T) {
	r, _, fc := openWith(t, 60, []api.Comment{draft(3, 1, 1, "mine"), thread(4, 1, 1, "sent")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('d'))
	o := r.dialog()
	view := ansi.Strip(o.View(tuitest.PlainTheme()))
	assert.Contains(t, view, "Draft 3 on line 1")
	assert.Contains(t, view, "mine")
	assert.NotContains(t, view, "utena comment")
	r.answer(o, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.NotContains(t, strings.Join(fc.Calls(), "\n"), "delete")
	r.send(tuitest.Key('d'))
	r.answer(r.dialog(), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, fc.Calls(), "delete t1 3")
	assert.NotContains(t, r.text(), "mine")
	assert.Contains(t, r.text(), "sent", "a sent comment stays")
	r.sent = nil
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('d'))
	assert.Empty(t, r.sent, "a line with no draft has nothing to delete")
}

func TestTheDeleteConfirmNamesTheLinesTheDraftIsOnInThisVersion(t *testing.T) {
	moved := draft(7, 1, 1, "followed")
	moved.CurVersion, moved.CurFrom, moved.CurTo = 2, ptr(3), ptr(4)
	r, _, _ := openWith(t, 60, []api.Comment{moved}, "a.txt",
		tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: "alpha\nnew\ngamma\ndelta"})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('d'))
	view := ansi.Strip(r.dialog().View(tuitest.PlainTheme()))
	assert.Contains(t, view, "Draft 7 on lines 3-4")
	assert.NotContains(t, view, "line 1")
}

func TestThreadsSitBesideTheirLinesWhenWide(t *testing.T) {
	c := thread(1, 2, 2, "needs a source")
	c.Replies = []api.CommentReply{{Number: 2, Author: "bo", Body: "agreed"}}
	r, _, _ := openWith(t, 100, []api.Comment{c}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	var row string
	for _, l := range strings.Split(r.text(), "\n") {
		if strings.Contains(l, "beta") {
			row = l
		}
	}
	assert.Contains(t, row, "│ #1 ann  line 2", "the head sits on the first line of the range")
	assert.Contains(t, r.text(), "↳ bo: agreed")
}

func TestAThreadHasARailAndItsRangeInTheHeadAndTheRepliesAreIndented(t *testing.T) {
	c := thread(1, 2, 3, "needs a source")
	c.Replies = []api.CommentReply{{Number: 2, Author: "bo", Body: "agreed"}}
	r, _, _ := openWith(t, 50, []api.Comment{c}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 50, Height: 20})
	r.send(tuitest.Key('v'))
	got := r.text()
	assert.Contains(t, got, "│ #1 ann  lines 2-3")
	assert.Contains(t, got, "│ needs a source")
	assert.Contains(t, got, "│   ↳ bo: agreed")
}

func TestAnOutdatedThreadHasARailAndNoRange(t *testing.T) {
	gone := thread(2, 2, 2, "gone")
	gone.CurVersion, gone.CurFrom, gone.CurTo, gone.Outdated, gone.Quote = 2, nil, nil, true, "beta"
	r, _, _ := openWith(t, 50, []api.Comment{gone}, "a.txt",
		tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: "alpha\nnew\ngamma\ndelta"})
	r.send(tea.WindowSizeMsg{Width: 50, Height: 20})
	r.send(tuitest.Key('v'))
	got := r.text()
	assert.Contains(t, got, "│ #2 ann · outdated")
	assert.NotContains(t, got, "line 2")
}

func TestThreadsSitUnderTheirLinesWhenNarrow(t *testing.T) {
	r, _, _ := openWith(t, 60, []api.Comment{thread(1, 2, 3, "needs a source")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	rows := strings.Split(r.text(), "\n")
	at := func(s string) int {
		for i, l := range rows {
			if strings.Contains(l, s) {
				return i
			}
		}
		return -1
	}
	require.NotEqual(t, -1, at("│ #1 ann  lines 2-3"))
	assert.Greater(t, at("│ #1 ann"), at("gamma"), "after the last line of the range")
	assert.Less(t, at("│ #1 ann"), at("delta"))
}

func TestAThreadFollowsItsLinesToALaterVersionOrShowsAsOutdated(t *testing.T) {
	moved := thread(1, 1, 1, "moved")
	moved.CurVersion, moved.CurFrom, moved.CurTo = 2, ptr(3), ptr(3)
	gone := thread(2, 2, 2, "gone")
	gone.CurVersion, gone.CurFrom, gone.CurTo, gone.Outdated, gone.Quote = 2, nil, nil, true, "beta"
	r, _, _ := openWith(t, 60, []api.Comment{moved, gone}, "a.txt",
		tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: "alpha\nnew\ngamma\ndelta"})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	r.send(tuitest.Key('v'))
	rows := strings.Split(r.text(), "\n")
	idx := func(s string) int {
		for i, l := range rows {
			if strings.Contains(l, s) {
				return i
			}
		}
		return -1
	}
	assert.Greater(t, idx("│ #1 ann  line 3"), idx("gamma"), "the moved thread sits at its new line")
	assert.Less(t, idx("│ #1 ann  line 3"), idx("delta"))
	assert.Contains(t, r.text(), "· outdated")
	assert.Contains(t, r.text(), "Outdated")
}

func TestADraftWaitingOnTheServerShowsAsSaving(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	assert.NotContains(t, r.text(), "saving")
	*r.cmts, _ = r.cmts.Add(comments.Ref{Item: "t1", Name: "a.txt", Version: 1}, 1, 1, "y")
	assert.Contains(t, r.text(), "saving…")
}

func TestOutdatedDraftsAreReachedByJPastTheLastLineAndEditedOrDeleted(t *testing.T) {
	gone := draft(5, 2, 2, "lost")
	gone.CurVersion, gone.CurFrom, gone.CurTo, gone.Outdated, gone.Quote = 2, nil, nil, true, "beta"
	kept := thread(6, 2, 2, "sent")
	kept.CurVersion, kept.CurFrom, kept.CurTo, kept.Outdated, kept.Quote = 2, nil, nil, true, "beta"
	r, _, fc := openWith(t, 60, []api.Comment{kept, gone}, "a.txt",
		tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: "alpha\nnew\ngamma\ndelta"})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	r.send(tuitest.Key('v'))
	for range 4 {
		r.send(tuitest.Key('j'))
	}
	r.send(tuitest.Key('c'))
	assert.Empty(t, r.sent, "there is no line to comment on there")
	r.send(tuitest.Key('e'))
	assert.Empty(t, r.sent, "a sent comment is not edited")
	r.send(tuitest.Key('j'))
	assert.Contains(t, r.text(), "▌> beta")
	r.send(tuitest.Key('e'))
	r.keys(append(typed("!"), enter())...)
	assert.Contains(t, fc.Calls(), "edit t1 5 lost!")
	r.send(tuitest.Key('d'))
	r.answer(r.dialog(), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, fc.Calls(), "delete t1 5")
}

func TestTheHeadSaysHowManyCommentsAreResolved(t *testing.T) {
	done := thread(2, 2, 2, "b")
	done.Resolved = &api.CommentResolved{By: "ann", In: 1}
	r, _, _ := openWith(t, 60, []api.Comment{thread(1, 1, 1, "a"), done, draft(3, 3, 3, "mine")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	assert.Contains(t, r.text(), "1 of 2 comments resolved", "drafts are not counted")
}

func TestAResolvedThreadFoldsToOneLineAndAnOpenOneShowsTheReply(t *testing.T) {
	done := thread(2, 2, 2, "settled\nsecond line of it")
	done.Resolved = &api.CommentResolved{By: "ann", In: 1}
	done.Replies = []api.CommentReply{{Number: 9, Author: "bo", Body: "hidden reply"}}
	open := thread(1, 3, 3, "still open")
	open.Replies = []api.CommentReply{{Number: 8, Author: "bo", Body: "fixed in v2"}}
	r, _, _ := openWith(t, 60, []api.Comment{open, done}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	r.send(tuitest.Key('v'))
	got := r.text()
	assert.Contains(t, got, "#2 ann [resolved in v1] settled")
	assert.NotContains(t, got, "second line of it")
	assert.NotContains(t, got, "hidden reply")
	assert.Contains(t, got, "still open")
	assert.Contains(t, got, "↳ bo: fixed in v2")
}

func TestRRepliesToTheThreadUnderTheCursorAndTheReplyShows(t *testing.T) {
	r, _, fc := openWith(t, 60, []api.Comment{thread(1, 2, 2, "why this")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	r.keys(tuitest.Key('v'), tuitest.Key('r'))
	assert.Empty(t, r.sent, "no thread on line 1")
	assert.NotContains(t, strings.Join(fc.Calls(), " "), "reply")
	r.keys(tuitest.Key('j'), tuitest.Key('r'))
	assert.Contains(t, r.text(), "why this", "the thread stays while the reply is written")
	r.keys(append(typed("fixed"), enter())...)
	assert.Contains(t, fc.Calls(), "reply t1 1 fixed")
	assert.Equal(t, "list t1 a.txt 1", fc.Calls()[len(fc.Calls())-1], "the version is read again")
	assert.Contains(t, r.text(), "↳ you: fixed")
}

func TestAnEmptyOrCancelledReplyIsNotSent(t *testing.T) {
	r, _, fc := openWith(t, 60, []api.Comment{thread(1, 1, 1, "why this")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.keys(tuitest.Key('v'), tuitest.Key('r'), enter())
	r.keys(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.NotContains(t, strings.Join(fc.Calls(), " "), "reply")
	assert.Contains(t, r.text(), "▌ 1  alpha", "esc left the editor and kept the line mode")
}

func TestRRepliesToAnOutdatedThreadToo(t *testing.T) {
	gone := thread(6, 2, 2, "sent")
	gone.CurVersion, gone.CurFrom, gone.CurTo, gone.Outdated, gone.Quote = 2, nil, nil, true, "beta"
	r, _, fc := openWith(t, 60, []api.Comment{gone}, "a.txt",
		tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: "alpha\nnew\ngamma\ndelta"})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	r.keys(tuitest.Key('v'))
	for range 4 {
		r.send(tuitest.Key('j'))
	}
	r.keys(tuitest.Key('r'))
	r.keys(append(typed("ok"), enter())...)
	assert.Contains(t, fc.Calls(), "reply t1 6 ok")
}

func TestXResolvesTheThreadUnderTheCursorAndItFolds(t *testing.T) {
	r, _, fc := openWith(t, 60, []api.Comment{thread(1, 2, 2, "why this")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	r.keys(tuitest.Key('v'), tuitest.Key('x'))
	assert.NotContains(t, strings.Join(fc.Calls(), " "), "resolve", "no thread on line 1")
	r.keys(tuitest.Key('j'), tuitest.Key('x'))
	assert.Contains(t, fc.Calls(), "resolve t1 1")
	assert.Contains(t, r.text(), "#1 ann [resolved in v1] why this")
	assert.Contains(t, r.text(), "1 of 1 comments resolved")
}

func TestXOnAThreadResolvedMeanwhileAsksTheServerAndTheConflictIsLeftToTheFrame(t *testing.T) {
	done := thread(1, 2, 2, "why this")
	done.Resolved = &api.CommentResolved{By: "bo", In: 1}
	r, _, fc := openWith(t, 60, []api.Comment{done}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('x'))
	assert.Contains(t, fc.Calls(), "resolve t1 1", "the server decides")
	assert.NotContains(t, r.text(), "saving", "a refused call is not in flight any more")
}

func TestOUnfoldsAResolvedThreadAndFoldsItAgain(t *testing.T) {
	done := thread(2, 2, 2, "settled\nsecond line of it")
	done.Resolved = &api.CommentResolved{By: "ann", In: 1}
	done.Replies = []api.CommentReply{{Number: 9, Author: "bo", Body: "the reply"}}
	r, _, _ := openWith(t, 60, []api.Comment{done}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 20})
	r.keys(tuitest.Key('v'), tuitest.Key('o'))
	assert.NotContains(t, r.text(), "second line of it", "no thread on line 1")
	r.keys(tuitest.Key('j'), tuitest.Key('o'))
	got := r.text()
	assert.Contains(t, got, "second line of it")
	assert.Contains(t, got, "↳ bo: the reply")
	assert.NotContains(t, got, "resolved in v1")
	r.keys(tuitest.Key('o'))
	assert.NotContains(t, r.text(), "second line of it")
}

func TestRepliesCanBeWrittenOnAResolvedThreadToo(t *testing.T) {
	done := thread(2, 2, 2, "settled")
	done.Resolved = &api.CommentResolved{By: "ann", In: 1}
	r, _, fc := openWith(t, 60, []api.Comment{done}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('r'))
	r.keys(append(typed("late"), enter())...)
	assert.Contains(t, fc.Calls(), "reply t1 2 late")
}

func TestLinesThatChangedSinceThePreviousVersionAreMarked(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt",
		tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: "alpha\nnew\ngamma\ndelta\nomega"})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('j'))
	r.send(tuitest.Key('j'))
	got := r.text()
	assert.Contains(t, got, " +2  new")
	assert.Contains(t, got, "+5  omega")
	assert.Contains(t, got, " 1  alpha")
	assert.Contains(t, got, " 4  delta")
	assert.NotContains(t, got, "beta")
}

func TestTheChangedLinesAreWorkedOutOnceNotOnEveryKey(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt",
		tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: "alpha\nnew\ngamma\ndelta"})
	var n int
	r.page.(*readerpage.Page).CountDiffs(&n)
	r.send(tea.WindowSizeMsg{Width: 60, Height: 8})
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('k'))
	assert.Contains(t, r.text(), " +2  new")
	assert.Equal(t, 1, n, "one run for the version on the page")
	r.keys(tuitest.Key('['), tuitest.Key(']'))
	assert.Equal(t, 1, n, "a version read again is not compared again")
}

func TestGoingBackToTheFirstVersionDropsTheChangedLineMarks(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt",
		tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: "alpha\nnew\ngamma\ndelta"})
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('k'))
	assert.Contains(t, r.text(), " +2  new")
	r.keys(tea.KeyPressMsg{Code: tea.KeyEscape}, tuitest.Key('['), tuitest.Key('v'))
	got := r.text()
	assert.Contains(t, got, "v1 of 2")
	assert.Contains(t, got, " 2  beta")
	assert.NotContains(t, got, "+")
}

func TestTheFirstVersionHasNoChangedLines(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	assert.NotContains(t, r.text(), "+")
}

func TestPastedTextShowsAtOnceAndAMultiLinePasteGrowsTheBoxOnScreen(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	r.keys(tuitest.Key('v'), tuitest.Key('c'))
	boxRows := func() int { return strings.Count(r.text(), "│") }
	before := boxRows()
	r.send(tea.PasteMsg{Content: "pasted one"})
	assert.Contains(t, r.text(), "pasted one", "no key was needed to show it")
	r.send(tea.PasteMsg{Content: "\ntwo\nthree\nfour\nfive\nsix"})
	assert.Greater(t, boxRows(), before, "the box grew")
	assert.Contains(t, r.text(), "╰", "the bottom of the box is still on screen")
	assert.Contains(t, r.text(), "six")
}

func TestVDoesNothingOnAFileThatIsNotText(t *testing.T) {
	r, _, _ := openWith(t, 60, nil, "a.bin", tuitest.Version{Name: "a.bin", Body: "\xff\xfe"})
	r.send(tuitest.Key('v'))
	assert.Contains(t, r.text(), "Not text")
}

func TestRSendsTheDraftsAsOneReviewAndTheyShowAsSent(t *testing.T) {
	r, _, fc := openWith(t, 60, []api.Comment{draft(1, 2, 2, "why this")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('R'))
	r.answer(r.dialog(), append(append([]tea.Msg{tea.KeyPressMsg{Code: tea.KeyTab}}, typed("ok")...), ctrlS())...)
	assert.Contains(t, fc.Calls(), "send t1 false ok", "comment only is the default")
	r.send(tuitest.Key('v'))
	assert.NotContains(t, r.text(), "[draft]")
}

func TestRCanSendTheItemBackWithAReason(t *testing.T) {
	r, _, fc := openWith(t, 60, []api.Comment{draft(1, 2, 2, "why this")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tuitest.Key('v'))
	r.send(tuitest.Key('R'))
	o := r.dialog()
	r.answer(o, tea.KeyPressMsg{Code: tea.KeyRight}, tea.KeyPressMsg{Code: tea.KeyTab})
	r.answer(o, ctrlS())
	assert.NotContains(t, strings.Join(fc.Calls(), "\n"), "send", "send back needs a reason")
	r.answer(o, append(typed("redo"), ctrlS())...)
	assert.Contains(t, fc.Calls(), "send t1 true redo")
}

func openThread(n int) api.Comment { return thread(n, 2, 2, "look here") }

func TestAVersionWithAnOpenThreadOpensInLineMode(t *testing.T) {
	r, _, _ := openWith(t, 60, []api.Comment{openThread(1)}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	got := r.text()
	assert.Contains(t, got, "▌ 1  alpha")
	assert.Contains(t, got, "look here")
}

func TestAVersionWithOnlyADraftOpensInLineMode(t *testing.T) {
	r, _, _ := openWith(t, 60, []api.Comment{draft(1, 2, 2, "my draft")}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	assert.Contains(t, r.text(), "▌ 1  alpha")
}

func TestAVersionWithNoOpenThreadOpensInReadingMode(t *testing.T) {
	done := openThread(1)
	done.Resolved = &api.CommentResolved{In: 1}
	for _, threads := range [][]api.Comment{nil, {done}} {
		r, _, _ := openWith(t, 60, threads, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
		got := r.text()
		assert.NotContains(t, got, "▌ 1")
		assert.Contains(t, got, "  1  alpha", "the gutter numbers the text")
		assert.Contains(t, got, "2  beta")
		assert.NotContains(t, got, "▌ 1", "no cursor")
	}
}

func TestEachVersionDecidesItsOwnMode(t *testing.T) {
	old := openThread(1)
	r, _, _ := openWith(t, 60, []api.Comment{old}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc}, tuitest.Version{Name: "a.txt", Body: doc})
	assert.NotContains(t, r.text(), "▌ 1", "v2 has no thread")
	r.send(tuitest.Key('['))
	assert.Contains(t, r.text(), "▌ 1  alpha")
}

func TestAnOpenThreadDoesNotTakeOverTheModeThePersonChose(t *testing.T) {
	r, _, _ := openWith(t, 60, []api.Comment{openThread(1)}, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	r.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	require.NotContains(t, r.text(), "▌ 1")
	r.send(comments.Listed{Ref: comments.Ref{Item: "t1", Name: "a.txt", Version: 1}, Comments: []api.Comment{openThread(1)}})
	assert.NotContains(t, r.text(), "▌ 1")
}

func TestTheRenderedKeyBarShowsUWhenThereIsAGoal(t *testing.T) {
	bar := func(r *reader, width int) string {
		var kb keybar.Model
		kb, _ = kb.Update(tea.WindowSizeMsg{Width: width, Height: 1})
		return ansi.Strip(kb.View(tuitest.PlainTheme(), "", r.page.Keys()))
	}
	for _, line := range []bool{false, true} {
		r, _, _ := openWith(t, 100, nil, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
		if line {
			r.keys(tuitest.Key('v'))
		}
		for _, w := range []int{80, 120} {
			assert.NotContains(t, bar(r, w), "u goal", "no goal, no u")
		}
		page, ok := r.page.(*readerpage.Page)
		require.True(t, ok)
		r.page = page.WithParent("g1")
		for _, w := range []int{80, 120} {
			assert.Contains(t, bar(r, w), "u goal", "line mode %v, %d columns", line, w)
		}
	}
}

// phoneReader opens a.txt at 46 columns, the phone layout.
func phoneReader(t *testing.T, threads ...api.Comment) (*reader, *tuitest.FakeComments) {
	r, _, fc := openWith(t, 46, threads, "a.txt", tuitest.Version{Name: "a.txt", Body: doc})
	return r, fc
}

func TestPhoneOpensInLineModeWithNoNumbersAndEveryRowFits(t *testing.T) {
	r, _ := phoneReader(t, thread(1, 2, 2, "a rather long comment that has to wrap inside the narrow column of a phone"))
	got := r.text()
	assert.Contains(t, got, "▌  alpha", "the mark stays, no v needed")
	assert.NotContains(t, got, "1  alpha", "no line numbers")
	for _, row := range strings.Split(got, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(row), 46, row)
	}
}

func TestPhoneCCommentsOnTheLineUnderTheCursorAndVStartsNoRange(t *testing.T) {
	r, fc := phoneReader(t)
	r.keys(tuitest.Key('v'), tuitest.Key('j'), tuitest.Key('c'))
	r.keys(append(typed("why b"), enter())...)
	assert.Contains(t, fc.Calls(), "add t1 a.txt 1 2-2 why b", "b types once there is text")
	assert.Contains(t, r.text(), "draft · not sent")
}

func TestPhoneEnterOrBOnAnEmptyCommentCancelsAndBGoesBackOnlyOutsideTheEditor(t *testing.T) {
	r, fc := phoneReader(t)
	r.keys(tuitest.Key('c'), enter())
	assert.NotContains(t, r.text(), "the comment is empty")
	assert.NotContains(t, r.text(), "╭", "the editor is closed")
	r.keys(tuitest.Key('c'), tuitest.Key('b'))
	assert.NotContains(t, r.text(), "╭")
	assert.Empty(t, r.sent)
	assert.NotContains(t, strings.Join(fc.Calls(), "\n"), "add")
	r.send(tuitest.Key('b'))
	assert.Equal(t, []tea.Msg{common.PopMsg{}}, r.sent)
}

func TestPhoneCaptionNamesBInPlaceOfEscWhileTheCommentIsEmpty(t *testing.T) {
	r, _ := phoneReader(t)
	r.keys(tuitest.Key('j'), tuitest.Key('c'))
	got := r.text()
	assert.Contains(t, got, "line 2 · enter comment · b cancel")
	assert.NotContains(t, got, "esc")
	r.keys(typed("x")...)
	got = r.text()
	assert.Contains(t, got, "line 2 · enter comment")
	assert.NotContains(t, got, "cancel", "b types a letter once there is text")
	assert.NotContains(t, got, "esc")
}

func TestPhoneKeyBarsAreHonestAboutB(t *testing.T) {
	r, _ := phoneReader(t)
	bar := func() []string {
		var got []string
		for _, b := range r.page.Keys().ShortHelp() {
			got = append(got, b.Help().Key+" "+b.Help().Desc)
		}
		return got
	}
	assert.Equal(t, []string{"j next line", "k previous line", "c comment", "R send review", "b back"}, bar())
	r.send(tuitest.Key('c'))
	assert.Equal(t, []string{"enter save", "b cancel when empty"}, bar())
}

func TestPhoneRXEAndDWorkOnTheLineUnderTheCursor(t *testing.T) {
	r, fc := phoneReader(t, thread(1, 1, 1, "sent"), draft(2, 2, 2, "mine"))
	r.keys(tuitest.Key('r'))
	r.keys(append(typed("re"), enter())...)
	assert.Contains(t, fc.Calls(), "reply t1 1 re")
	r.keys(tuitest.Key('x'))
	assert.Contains(t, fc.Calls(), "resolve t1 1")
	r.keys(tuitest.Key('j'), tuitest.Key('e'))
	r.keys(append(typed("!"), enter())...)
	assert.Contains(t, fc.Calls(), "edit t1 2 mine!")
	r.keys(tuitest.Key('j'), tuitest.Key('d'))
	r.answer(r.dialog(), tuitest.Key('b'))
	assert.NotContains(t, strings.Join(fc.Calls(), "\n"), "delete", "b cancels the delete confirm")
	r.send(tuitest.Key('d'))
	r.answer(r.dialog(), enter())
	assert.Contains(t, fc.Calls(), "delete t1 2")
}
