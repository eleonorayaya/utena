package taskpage_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/common"
	"github.com/eleonorayaya/utena/internal/tui/components/form"
	"github.com/eleonorayaya/utena/internal/tui/components/keybar"
	"github.com/eleonorayaya/utena/internal/tui/components/status"
	"github.com/eleonorayaya/utena/internal/tui/keymap"
	"github.com/eleonorayaya/utena/internal/tui/pages/taskpage"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/comments"
	"github.com/eleonorayaya/utena/internal/tui/store/diff"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func items() []api.WorkItem {
	return []api.WorkItem{
		{ID: "g1", Type: "goal", Status: "open", Title: "First goal", Description: "Make it work."},
		{ID: "t1", Type: "task", Status: "closed", Title: "Build it", Parent: "g1"},
		{ID: "t2", Type: "task", Status: "open", Title: "Test it", Parent: "g1", After: []string{"t1"}, Description: "Run the tests.", Acceptance: "They pass."},
		{ID: "t3", Type: "task", Status: "open", Title: "Ship it", Parent: "g1", After: []string{"t2"}},
		{ID: "t4", Type: "task", Status: "in_review", Title: "Review it", Parent: "g1", Notes: "Done by ws.impl: PR 13", Done: true, Approver: "owner", Acceptance: "It is reviewed.", Links: []string{"https://example.test/pull/13"}},
		{ID: "t5", Type: "task", Status: "in_review", Title: "Long one", Parent: "g1", Notes: "Done by ws.impl: " + strings.Repeat("Many words of a long note. ", 40), Done: true, Approver: "owner", Links: []string{"https://example.test/pull/14"}, Acceptance: strings.Repeat("A long acceptance line. ", 30)},
		{ID: "t6", Type: "task", Status: "open", Title: "Everything", Parent: "g1", After: []string{"t1"}, Description: "Say it.", Acceptance: "It is said.", Notes: "A note."},
		{ID: "t7", Type: "task", Status: "closed", Title: "Shipped", Parent: "g1", Creator: "lead", CreatedAt: stamp(11, 8, 31), ClosedAt: stamp(12, 9, 5), CloseReason: "Approved by me", Notes: "Sent back by me: fix it\nDone by ws.impl: PR 9\nA later note.", Links: []string{"https://example.test/pull/9"}},
		{ID: "t9", Type: "task", Status: "open", Title: "Chatty", Parent: "g1", Notes: strings.Repeat("A long note with many words. ", 20) + "\nShort."},
		{ID: "t8", Type: "task", Status: "open", Title: "Redo", Parent: "g1", Notes: "Done by ws.impl: PR 8\nSent back by me: no"},
	}
}

// stamp is a December day and time, in the local zone the page draws in.
func stamp(day, hour, min int) *time.Time {
	t := time.Date(2026, time.December, day, hour, min, 0, 0, time.Local)
	return &t
}

func host(th *theme.Theme, id string, sent *[]tea.Msg) *tuitest.Host {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	art := artifacts.Store{}
	var page common.Page = taskpage.New(id, &s, &art, &comments.Store{}, &diff.Store{}, th)
	return &tuitest.Host{
		Theme: th,
		OnMsg: func(msg tea.Msg) tea.Cmd {
			var cmd tea.Cmd
			page, cmd = page.Update(msg)
			if cmd != nil && sent != nil {
				out := cmd()
				switch out.(type) {
				case form.Submitted, form.Cancelled: // the form's answer goes back to the page, as the frame does
					page, cmd = page.Update(out)
					out = nil
					if cmd != nil {
						out = cmd()
					}
				}
				if out != nil {
					*sent = append(*sent, out)
				}
			}
			return nil
		},
		Draw: func(*theme.Theme) string { return page.View() },
	}
}

func text(t *testing.T, id string, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	return textAt(t, 80, id, msgs...)
}

func textAt(t *testing.T, width int, id string, msgs ...tea.Msg) (string, []tea.Msg) {
	t.Helper()
	var sent []tea.Msg
	got, ok := tuitest.Run(t, host(tuitest.PlainTheme(), id, &sent), width, 100, append([]tea.Msg{tea.WindowSizeMsg{Width: width, Height: 100}}, msgs...)...).(*tuitest.Host)
	require.True(t, ok)
	lines := strings.Split(ansi.Strip(got.Frame()), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n"), sent
}

func TestAPlainTaskIsGoalTitleStateThenItsSectionsInOrder(t *testing.T) {
	got, _ := text(t, "t2")
	assert.Equal(t, "Goal: First goal\n\n"+titled("Test it", "t2", "Open")+"\n\nDescription\nRun the tests.\n\nAcceptance criteria\nThey pass.\n\nBlocked by\nBuild it (closed)", flat(tuitest.Trimmed(got)))
}

func TestATaskAwaitingMeShowsTheGoalTitleAndStateThenTheApprovalBlock(t *testing.T) {
	got, _ := text(t, "t4")
	assert.Equal(t, "Goal: First goal\n\n"+titled("Review it", "t4", "Needs you")+"\nreviewer owner · PR #13\n\n◆ Waiting for your approval  t4\n\nCompletion note\nDone by ws.impl: PR 13\nhttps://example.test/pull/13\n\nAcceptance criteria\nIt is reviewed.\n\n a  Approve    s  Send back", flat(tuitest.Trimmed(got)))
}

func TestTheSendBackFormReplacesTheKeysAndSitsBetweenTheTitleAndTheApprovalBlock(t *testing.T) {
	got, _ := text(t, "t4", tuitest.Key('s'))
	assert.Equal(t, "Goal: First goal\n\n"+titled("Review it", "t4", "Needs you")+"\nreviewer owner · PR #13\n\nSend back t4: reason  INSERT\n▎\n\n◆ Waiting for your approval  t4\n\nCompletion note\nDone by ws.impl: PR 13\nhttps://example.test/pull/13\n\nAcceptance criteria\nIt is reviewed.", flat(tuitest.Trimmed(got)))
}

func TestTheApprovalBlockIsDrawnInTheNeedsRole(t *testing.T) {
	th := tuitest.RoleTheme()
	h, ok := tuitest.Run(t, host(th, "t4", nil), 80, 30, tea.WindowSizeMsg{Width: 80, Height: 28}).(*tuitest.Host)
	require.True(t, ok)
	assert.Contains(t, h.Frame(), status.Needs.Glyph(th))
}

func TestPageKeysScrollSoTheLastLineIsReachableAndNothingIsCut(t *testing.T) {
	for _, size := range [][2]int{{46, 30}, {120, 36}} {
		for _, down := range []tea.Msg{tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}} {
			var sent []tea.Msg
			var msgs []tea.Msg
			for range 30 {
				msgs = append(msgs, down)
			}
			got, ok := tuitest.Run(t, host(tuitest.PlainTheme(), "t5", &sent), size[0], size[1], append([]tea.Msg{tea.WindowSizeMsg{Width: size[0], Height: size[1]}}, msgs...)...).(*tuitest.Host)
			require.True(t, ok)
			lines := strings.Split(strings.TrimRight(ansi.Strip(got.Frame()), "\n "), "\n")
			assert.True(t, strings.HasSuffix(strings.TrimSpace(lines[len(lines)-1]), "s  Send back"), "%v: %q", size, lines[len(lines)-1])
			assert.LessOrEqual(t, len(lines), size[1], size)
		}
	}
	top, _ := text(t, "t5", tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: tea.KeyPgUp}, tea.KeyPressMsg{Code: tea.KeyPgUp})
	assert.True(t, strings.HasPrefix(top, "Goal: First goal"), top)
}

func barOf(km keymap.KeyMap) string {
	var b keybar.Model
	b, _ = b.Update(tea.WindowSizeMsg{Width: 200, Height: 1})
	return ansi.Strip(b.View(tuitest.PlainTheme(), "", km))
}

func TestTheKeyBarHasNoNavigationKeysButKeepsTheOthers(t *testing.T) {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	km := taskpage.New("t4", &s, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()).Keys()
	got := barOf(km)
	for _, s := range []string{"down", "up", "scroll up", "scroll down"} {
		assert.NotContains(t, got, s)
	}
	assert.Contains(t, got, "approve")
	assert.Contains(t, got, "send back")
	var inFull []string
	for _, g := range km.FullHelp() {
		for _, b := range g {
			inFull = append(inFull, b.Help().Key)
		}
	}
	assert.Contains(t, inFull, "pgup", "the ? help still lists the page keys")
}

func TestTheKeyBarListsTheScrollKeys(t *testing.T) {
	var names []string
	for _, b := range taskpage.New("t2", &work.Store{}, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()).Keys().ShortHelp() {
		names = append(names, b.Help().Key)
	}
	assert.Contains(t, names, "pgup")
	assert.Contains(t, names, "pgdn")
}

func TestScrollKeysStayInTheOpenForm(t *testing.T) {
	h := host(tuitest.PlainTheme(), "t5", nil)
	got, ok := tuitest.Run(t, h, 46, 30, tea.WindowSizeMsg{Width: 46, Height: 30}, tuitest.Key('s'), tuitest.Key('x'), tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, tea.KeyPressMsg{Code: tea.KeyPgDown}, tea.KeyPressMsg{Code: tea.KeyPgUp}).(*tuitest.Host)
	require.True(t, ok)
	frame := ansi.Strip(got.Frame())
	assert.True(t, strings.HasPrefix(frame, "Goal: First goal"), frame)
	assert.Contains(t, frame, "x")
}

func TestOpeningTheFormWhileScrolledDownShowsIt(t *testing.T) {
	got, _ := text(t, "t5", tea.KeyPressMsg{Code: tea.KeyPgDown}, tuitest.Key('s'))
	assert.Contains(t, got, "Send back t5: reason")
	h := host(tuitest.PlainTheme(), "t5", nil)
	g, ok := tuitest.Run(t, h, 46, 30, tea.WindowSizeMsg{Width: 46, Height: 30}, tea.KeyPressMsg{Code: tea.KeyPgDown}, tuitest.Key('s')).(*tuitest.Host)
	require.True(t, ok)
	assert.Contains(t, ansi.Strip(g.Frame()), "Send back t5: reason")
}

func TestTheTaskShowsItsGoalDetailsNotesAndWhatBlocksIt(t *testing.T) {
	got, _ := text(t, "t2")
	assert.Contains(t, got, "Goal: First goal")
	assert.Contains(t, got, "Blocked by\nBuild it (closed)")
	assert.Contains(t, got, "Run the tests.")
	assert.Contains(t, got, "They pass.")
}

func TestTheCompletionNoteShowsOnceWithItsLinkAndTheRestIsActivitySetApart(t *testing.T) {
	got, _ := text(t, "t7")
	assert.Equal(t, "Goal: First goal\n\n"+titled("Shipped", "t7", "Done")+"\nPR #9\n\nCompletion note\nDone by ws.impl: PR 9\nhttps://example.test/pull/9\n\nActivity\nDec 11 08:31 Created by lead\n1. Sent back by me: fix it\n3. A later note.\nDec 12 09:05 Closed: Approved by me", flat(tuitest.Trimmed(got)))
	assert.Equal(t, 1, strings.Count(got, "Done by ws.impl: PR 9"))
}

func TestANoteAfterASendBackIsActivityNotACompletionNote(t *testing.T) {
	got, _ := text(t, "t8")
	assert.NotContains(t, got, "Completion note")
	assert.Contains(t, got, "Activity\n1. Done by ws.impl: PR 8\n2. Sent back by me: no")
}

func TestTheTaskIDShowsBesideTheTitleAndInTheApprovalBlockAtEveryWidth(t *testing.T) {
	for _, w := range []int{120, 80, 40} {
		h := host(tuitest.PlainTheme(), "t4", nil)
		got, ok := tuitest.Run(t, h, w, 60, tea.WindowSizeMsg{Width: w, Height: 60}).(*tuitest.Host)
		require.True(t, ok)
		s := ansi.Strip(got.Frame())
		assert.Regexp(t, "(?m)^Review it  t4 +Needs you$", s, w)
		assert.Regexp(t, "(?m)^◆ Waiting for your approval  t4 *$", s, w)
	}
}

func TestALongIDIsNotCutInTheApprovalHeading(t *testing.T) {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	it := items()
	it[4].ID = "ut-v8xs.100"
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: it}})
	for _, w := range []int{40, 30} {
		var page common.Page = taskpage.New("ut-v8xs.100", &s, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme())
		page.Update(tea.WindowSizeMsg{Width: w, Height: 100})
		lines := strings.Split(ansi.Strip(page.View()), "\n")
		head := lines[slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "◆") })]
		assert.Contains(t, head, "  ut-v8xs.100", w)
		assert.LessOrEqual(t, ansi.StringWidth(head), w, w)
	}
}

func TestTheApprovalBlockFollowsTheTaskTitleAndState(t *testing.T) {
	got, _ := text(t, "t4")
	assert.Contains(t, got, titled("Review it", "t4", "Needs you")+"\nreviewer owner · PR #13\n\n◆ Waiting for your approval  t4\n\nCompletion note\nDone by ws.impl: PR 13\nhttps://example.test/pull/13\n\nAcceptance criteria\nIt is reviewed.\n\n a  Approve    s  Send back")
	assert.Equal(t, 1, strings.Count(got, "It is reviewed."), "the acceptance is not shown twice")
}

func TestAt46ColumnsApproveAndSendBackAreStackedAndTheKeysWork(t *testing.T) {
	got, _ := textAt(t, 46, "t4")
	assert.Contains(t, got, "It is reviewed.\n\n a  Approve\n s  Send back")
	_, sent := textAt(t, 46, "t4", tuitest.Key('a'))
	assert.Equal(t, []tea.Msg{work.ApproveMsg{ID: "t4"}}, sent)
	_, sent = textAt(t, 46, "t4", tuitest.Key('s'), tuitest.Key('x'), tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, []tea.Msg{work.SendBackMsg{ID: "t4", Reason: "x"}}, sent)
}

func TestAnApprovedTaskGoesBackAndAFailedApproveStays(t *testing.T) {
	_, sent := text(t, "t4", work.Approved{ID: "t4"})
	assert.Equal(t, []tea.Msg{common.PopMsg{}}, sent)
	_, sent = text(t, "t4", work.Approved{ID: "t4", Err: errors.New("no")}, work.Approved{ID: "other"})
	assert.Empty(t, sent)
}

func TestATaskNotAwaitingMeShowsNoApprovalBlock(t *testing.T) {
	got, _ := text(t, "t2")
	assert.NotContains(t, got, "Waiting for your approval")
	assert.Contains(t, got, "They pass.")
}

func TestEscAndBGoBack(t *testing.T) {
	for _, k := range []tea.Msg{tea.KeyPressMsg{Code: tea.KeyEscape}, tuitest.Key('b')} {
		_, sent := text(t, "t2", k)
		assert.Equal(t, []tea.Msg{common.BackMsg{ID: "t2"}}, sent)
	}
}

func TestATaskTheStoreDoesNotHaveIsSaidPlainly(t *testing.T) {
	got, _ := text(t, "gone")
	assert.Equal(t, "No task gone.", got)
}

func TestAApprovesATaskWaitingForReviewAndNoOtherTask(t *testing.T) {
	_, sent := text(t, "t4", tuitest.Key('a'))
	assert.Equal(t, []tea.Msg{work.ApproveMsg{ID: "t4"}}, sent)
	_, sent = text(t, "t2", tuitest.Key('a'))
	assert.Empty(t, sent)
}

func typed(s string) []tea.Msg {
	var out []tea.Msg
	for _, r := range s {
		out = append(out, tuitest.Key(r))
	}
	return out
}

var enter, esc = tea.KeyPressMsg{Code: tea.KeyEnter}, tea.KeyPressMsg{Code: tea.KeyEscape}

func TestSOpensTheReasonFormAndEnterSendsTheTaskBackWithIt(t *testing.T) {
	got, sent := text(t, "t4", append(append([]tea.Msg{tuitest.Key('s')}, typed("q ?")...), enter)...)
	assert.Equal(t, []tea.Msg{work.SendBackMsg{ID: "t4", Reason: "q ?"}}, sent, "q and ? are text in the form")
	assert.NotContains(t, got, "Send back t4: reason")

	got, _ = text(t, "t4", tuitest.Key('s'))
	assert.Contains(t, got, "Send back t4: reason")
}

func TestAResizeReachesTheOpenForm(t *testing.T) {
	got, _ := text(t, "t4", append([]tea.Msg{tuitest.Key('s'), tea.WindowSizeMsg{Width: 30, Height: 28}}, typed(strings.Repeat("x", 60))...)...)
	for _, l := range strings.Split(got, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(l), 30, l)
	}
	assert.Contains(t, got, "Send back t4: reason")
}

func TestEscCancelsTheFormAndAnEmptyReasonIsNotSent(t *testing.T) {
	got, sent := text(t, "t4", tuitest.Key('s'), esc, esc)
	assert.Empty(t, sent)
	assert.NotContains(t, got, "Send back t4: reason")

	got, sent = text(t, "t4", tuitest.Key('s'), enter)
	assert.Empty(t, sent)
	assert.Contains(t, got, "a reason is needed")
}

func TestDescriptionAcceptanceNotesAndBlockedByComeInThatOrder(t *testing.T) {
	got, _ := text(t, "t6")
	assert.Equal(t, "Goal: First goal\n\n"+titled("Everything", "t6", "Open")+"\n\nDescription\nSay it.\n\nAcceptance criteria\nIt is said.\n\nActivity\n1. A note.\n\nBlocked by\nBuild it (closed)", flat(tuitest.Trimmed(got)))
}

func TestTheReasonFormIsOnScreenAboveTheApprovalBlockWithItsErrorUnderTheField(t *testing.T) {
	for _, size := range [][2]int{{38, 26}, {100, 32}, {46, 30}, {120, 36}} { // the page's own size
		var sent []tea.Msg
		h := host(tuitest.PlainTheme(), "t5", &sent)
		got, ok := tuitest.Run(t, h, size[0], size[1], tea.WindowSizeMsg{Width: size[0], Height: size[1]}, tuitest.Key('s'), enter).(*tuitest.Host)
		require.True(t, ok)
		lines := strings.Split(ansi.Strip(got.Frame()), "\n")
		at := func(s string) int {
			return slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, s) })
		}
		label, errLine, approval := at("Send back t5: reason"), at("a reason is needed"), at("Waiting for your approval")
		require.GreaterOrEqual(t, label, 0, "the form is scrolled into view: %v", size)
		assert.Greater(t, errLine, label, size)
		assert.Less(t, errLine, size[1], size)
		assert.LessOrEqual(t, len(lines), size[1], size)
		assert.True(t, approval < 0 || approval > errLine, size)
		var down []tea.Msg
		for range 30 {
			down = append(down, tea.KeyPressMsg{Code: tea.KeyPgDown})
		}
		bottom, ok := tuitest.Run(t, h, size[0], size[1], down...).(*tuitest.Host)
		require.True(t, ok)
		assert.Contains(t, ansi.Strip(bottom.Frame()), "acceptance line.", size, "the end of the page is reachable with the form open")
		assert.NotContains(t, ansi.Strip(bottom.Frame()), "Goal: First goal", size)
		// the title and the graph are above, reachable by scrolling up
		var up []tea.Msg
		for range 30 {
			up = append(up, tea.KeyPressMsg{Code: tea.KeyPgUp})
		}
		top, ok := tuitest.Run(t, h, size[0], size[1], up...).(*tuitest.Host)
		require.True(t, ok)
		frame := ansi.Strip(top.Frame())
		assert.Contains(t, frame, "Goal: First goal", size)
		assert.Contains(t, frame, "Long one", size)
	}
}

func TestTheApprovalBlockShowsWhileNoFormIsOpenAndHasTheKeysOnlyThen(t *testing.T) {
	got, _ := text(t, "t5")
	assert.Contains(t, got, "◆ Waiting for your approval")
	assert.Contains(t, got, "a  Approve")
	assert.Contains(t, got, "s  Send back")

	got, _ = text(t, "t5", tuitest.Key('s'))
	assert.Contains(t, got, "Waiting for your approval")
	assert.NotContains(t, got, "a  Approve")
	assert.NotContains(t, got, "s  Send back")
}

func TestSDoesNothingOnOtherTasks(t *testing.T) {
	got, sent := text(t, "t2", tuitest.Key('s'))
	assert.Empty(t, sent)
	assert.NotContains(t, got, "Send back t2: reason")
}

func TestTheKeyBarOffersApproveOnlyOnATaskAwaitingMe(t *testing.T) {
	for id, want := range map[string]bool{"t4": true, "t2": false} {
		s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
		s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
		var names []string
		for _, b := range taskpage.New(id, &s, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()).Keys().ShortHelp() {
			names = append(names, b.Help().Desc)
		}
		assert.Equal(t, want, slices.Contains(names, "approve"), id)
	}
}

func TestTheTitleIsTheGoalTitleThenTheTaskTitle(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	title := func(id string) string {
		return taskpage.New(id, &s, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()).Title()
	}
	assert.Equal(t, "First goal › Test it", title("t2"))
	assert.Equal(t, "nope", title("nope"), "a task not in the store")
	orphan, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: []api.WorkItem{{ID: "t9", Type: "task", Title: "Alone"}}}})
	assert.Equal(t, "Alone", taskpage.New("t9", &orphan, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()).Title())
}

func TestUOpensTheGoalOfTheTask(t *testing.T) {
	got, sent := text(t, "t2", tuitest.Key('u'))
	assert.Contains(t, got, "Goal: First goal")
	assert.Equal(t, []tea.Msg{common.OpenMsg{Route: "goal", ID: "g1"}}, sent)
}

func TestUIsOnTheKeyBarWhileTheTaskHasAGoal(t *testing.T) {
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	page := func(id string) *taskpage.Page {
		return taskpage.New(id, &s, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme())
	}
	listed := func(id string) []string {
		var out []string
		for _, b := range page(id).Keys().ShortHelp() {
			out = append(out, b.Help().Key)
		}
		return out
	}
	assert.Contains(t, listed("t2"), "u")
	assert.NotContains(t, listed("nope"), "u")
	assert.Equal(t, "g1", page("t2").ParentID())
}

// flat is the page text without the compact graph, which sits between the goal line and the next blank line.
// titled is a title with its state at the right of an 80-cell row, as the page draws it.
func titled(title, id, state string) string {
	return fmt.Sprintf("%-*s%s", 80-len(state), title+"  "+id, state)
}

func flat(got string) string {
	lines := strings.Split(got, "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "Goal: ") })
	if i < 0 {
		return got
	}
	j := i + 1
	for j < len(lines) && lines[j] != "" {
		j++
	}
	return strings.Join(append(lines[:i+1:i+1], lines[j:]...), "\n")
}

func TestTheGoalTitleIsFollowedByTheGraphWithThisTaskMarked(t *testing.T) {
	got, _ := text(t, "t3")
	assert.True(t, strings.HasPrefix(got, "Goal: First goal\n"), got)
	for _, title := range []string{"Build it", "Test it", "Ship it", "Review it", "Goal done"} {
		assert.Contains(t, got, title)
	}
	var marked []string
	for _, l := range strings.Split(got, "\n") {
		if strings.HasPrefix(l, "▍") {
			marked = append(marked, l)
		}
	}
	require.Len(t, marked, 1, got)
	assert.Contains(t, marked[0], "Ship it")
	assert.Contains(t, marked[0], "●")
}

func TestTheLineNamesWhatBlocksTheTaskAndWhatItUnblocks(t *testing.T) {
	got, _ := text(t, "t3")
	assert.Contains(t, got, "\nblocked by Test it\n")
	assert.NotContains(t, got, "unblocks")
	got, _ = text(t, "t2")
	assert.Contains(t, got, "\nunblocks Ship it\n", "Build it is closed, so it is not waited on")
	assert.NotContains(t, got, "blocked by Build it")
	got, _ = text(t, "t4")
	assert.NotContains(t, got, "blocked by")
	assert.NotContains(t, got, "unblocks")
}

func TestLessAndGreaterMoveToTheTasksItWaitsOnAndUnblocks(t *testing.T) {
	got, sent := text(t, "t2", tuitest.Key('>'))
	assert.Contains(t, flat(got), titled("Ship it", "t3", "Blocked"))
	assert.Contains(t, got, "blocked by Test it")
	assert.Equal(t, []tea.Msg{artifacts.ListMsg{Item: "t3"}}, sent)
	got, _ = text(t, "t3", tuitest.Key('<'), tuitest.Key('<'))
	assert.Contains(t, flat(got), titled("Build it", "t1", "Done"), "two steps back along the chain")
	got, _ = text(t, "t3", tuitest.Key('<'), tuitest.Key('>'))
	assert.Contains(t, flat(got), titled("Ship it", "t3", "Blocked"))
	got, sent = text(t, "t3", tuitest.Key('>'))
	assert.Contains(t, flat(got), titled("Ship it", "t3", "Blocked"), "nothing waits on it")
	assert.Empty(t, sent)
	got, _ = text(t, "t1", tuitest.Key('<'))
	assert.Contains(t, flat(got), titled("Build it", "t1", "Done"), "it waits on nothing")
}

func TestBackAfterMovingStillPopsOnce(t *testing.T) {
	_, sent := text(t, "t2", tuitest.Key('>'), tuitest.Key('b'))
	assert.Equal(t, []tea.Msg{artifacts.ListMsg{Item: "t3"}, common.BackMsg{ID: "t3"}}, sent)
}

func TestTheKeyBarListsLessAndGreaterOnlyWhereTheyMove(t *testing.T) {
	keys := func(id string) []string {
		var names []string
		for _, b := range taskpage.New(id, workStore(), &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme()).Keys().ShortHelp() {
			names = append(names, b.Help().Key)
		}
		return names
	}
	assert.Contains(t, keys("t2"), "<")
	assert.Contains(t, keys("t2"), ">")
	assert.NotContains(t, keys("t3"), ">")
	assert.NotContains(t, keys("t1"), "<")
}

func workStore() *work.Store {
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	return &s
}

func TestAt46ColumnsTheTaskShowsInItsGoalWithoutTheBlockedByLine(t *testing.T) {
	got, _ := textAt(t, 46, "t2")
	assert.Contains(t, got, "Goal: First goal\n")
	assert.Contains(t, got, "Test it")
	assert.NotContains(t, got, "blocked by")
	assert.NotContains(t, got, "unblocks")
	for _, l := range strings.Split(got, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(l), 46, l)
	}
}

func TestTheTaskTitleAndItsStateAreOnTheFirstScreenAtBothSizes(t *testing.T) {
	for _, size := range [][2]int{{120, 36}, {46, 30}} {
		for _, id := range []string{"t5", "t2"} { // one awaiting me, with the longest review block, and a plain one
			got, ok := tuitest.Run(t, host(tuitest.PlainTheme(), id, nil), size[0], size[1], tea.WindowSizeMsg{Width: size[0], Height: size[1]}).(*tuitest.Host)
			require.True(t, ok)
			lines := strings.Split(ansi.Strip(got.Frame()), "\n")
			require.LessOrEqual(t, len(lines), size[1], size)
			title, state := "Long one", "Needs you"
			if id == "t2" {
				title, state = "Test it", "Open"
			}
			i := slices.IndexFunc(lines, func(l string) bool {
				return strings.HasPrefix(l, title) && strings.HasSuffix(strings.TrimRight(l, " "), state)
			})
			assert.GreaterOrEqual(t, i, 0, "%v %s: title and state on one row of the first screen\n%s", size, id, strings.Join(lines, "\n"))
			assert.NotContains(t, strings.Join(lines, "\n"), "in_review")
			assert.NotContains(t, strings.Join(lines, "\n"), "in_progress")
		}
	}
}

func TestTheStateIsAWordInItsStatusColourAtTheRightOfTheTitle(t *testing.T) {
	th := theme.New(config.Theme{}, true, false)
	h := host(th, "t7", nil)
	got, ok := tuitest.Run(t, h, 80, 100, tea.WindowSizeMsg{Width: 80, Height: 100}).(*tuitest.Host)
	require.True(t, ok)
	var row string
	for _, l := range strings.Split(got.Frame(), "\n") {
		if strings.HasPrefix(ansi.Strip(l), "Shipped") {
			row = l
		}
	}
	require.NotEmpty(t, row)
	assert.True(t, strings.HasSuffix(strings.TrimRight(ansi.Strip(row), " "), "Done"), row)
	assert.Contains(t, row, th.Fg(theme.RoleDone).Render("Done"), "the word is drawn in the done role")
}

func TestTheGoalDescriptionIsClampedToThreeLinesUnderItsTitle(t *testing.T) {
	its := items()
	its[0].Description = strings.Repeat("word ", 80)
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: its}})
	var p common.Page = taskpage.New("t2", &s, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme())
	p, _ = p.Update(tea.WindowSizeMsg{Width: 46, Height: 60})
	lines := strings.Split(ansi.Strip(p.View()), "\n")
	require.Equal(t, "Goal: First goal", strings.TrimSpace(lines[0]))
	for _, l := range lines[1:4] {
		assert.Contains(t, l, "word")
	}
	assert.True(t, strings.HasSuffix(strings.TrimSpace(lines[3]), "…"), lines[3])
	assert.NotContains(t, lines[4], "word", "the fourth line is the graph")
}

func infoOf(t *testing.T, its []api.WorkItem, d *diff.Store) string {
	t.Helper()
	s, _ := work.New(nil).Update(work.Listed{List: api.WorkListResponse{Items: its}})
	var p common.Page = taskpage.New("t1", &s, &artifacts.Store{}, &comments.Store{}, d, tuitest.PlainTheme())
	p, _ = p.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
	lines := strings.Split(ansi.Strip(p.View()), "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "Title") })
	require.GreaterOrEqual(t, i, 0)
	return strings.TrimSpace(lines[i+1])
}

func loadedDiff() *diff.Store {
	d := diff.New(nil)
	d, _ = d.Update(diff.Fetched{Item: "t1", Repos: []diff.Repo{{Name: "utena", Files: diff.Parse("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1,2 +1,3 @@\n a\n-b\n+c\n+d\n")}}})
	return &d
}

func TestTheLineUnderTheTitleHasHolderReviewerPullRequestAndDiffCounts(t *testing.T) {
	task := api.WorkItem{ID: "t1", Type: "task", Status: "in_progress", Title: "Title", Assignee: "ws-a.impl", Approver: "ws-a.reviewer", Links: []string{"https://example.test/o/r/pull/296"}}
	assert.Equal(t, "ws-a.impl · reviewer ws-a.reviewer · PR #296 +2 −1", infoOf(t, []api.WorkItem{task}, loadedDiff()))
}

func TestPartsWithoutDataAreLeftOutOfTheLineUnderTheTitle(t *testing.T) {
	task := api.WorkItem{ID: "t1", Type: "task", Status: "open", Title: "Title", Assignee: "ws-a.impl", Approver: "none", Description: "Body."}
	assert.Equal(t, "ws-a.impl", infoOf(t, []api.WorkItem{task}, &diff.Store{}), "no reviewer, no PR, diff not loaded")
	task.Assignee, task.Approver = "", "person:me"
	assert.Equal(t, "reviewer person:me", infoOf(t, []api.WorkItem{task}, &diff.Store{}))
	task.Approver, task.Links = "", []string{"https://example.test/not-a-pr"}
	assert.Empty(t, infoOf(t, []api.WorkItem{task}, &diff.Store{}), "nothing: the blank line before the next section follows the title")
	assert.Equal(t, "+2 −1", infoOf(t, []api.WorkItem{task}, loadedDiff()), "counts without a PR number")
}

func TestTheLineUnderTheTitleIsInTheMutedRole(t *testing.T) {
	th := theme.New(config.Theme{}, true, false)
	h := host(th, "t4", nil)
	got, ok := tuitest.Run(t, h, 80, 100, tea.WindowSizeMsg{Width: 80, Height: 100}).(*tuitest.Host)
	require.True(t, ok)
	assert.Contains(t, got.Frame(), th.Fg(theme.RoleTextMuted).Render("reviewer owner · PR #13"))
}

func TestActivityIsOneEntryPerLineWithNumbersAndDatesWhereTheDataHasThem(t *testing.T) {
	got, _ := text(t, "t7")
	assert.Contains(t, got, "Activity\nDec 11 08:31 Created by lead\n1. Sent back by me: fix it\n3. A later note.\nDec 12 09:05 Closed: Approved by me")
}

func TestALongNoteIsClampedToThreeLinesAndTheNotesKeyOpensIt(t *testing.T) {
	lines := func(s string) []string {
		var out []string
		for _, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(l, "1. ") || strings.HasPrefix(l, "   ") && !strings.Contains(l, "Activity") {
				out = append(out, l)
			}
		}
		return out
	}
	closed, _ := text(t, "t9")
	shown := lines(closed[strings.Index(closed, "Activity"):])
	require.Len(t, shown, 3)
	assert.True(t, strings.HasSuffix(shown[2], "…"), shown)
	assert.Contains(t, closed[strings.Index(closed, "Activity"):], "2. Short.")
	opened, _ := text(t, "t9", tuitest.Key('m'))
	full := opened[strings.Index(opened, "Activity"):]
	assert.NotContains(t, full, "…")
	assert.Greater(t, len(lines(full)), 3)
	again, _ := text(t, "t9", tuitest.Key('m'), tuitest.Key('m'))
	assert.Equal(t, closed, again)
}

func TestTheNotesKeyIsOnTheKeyBarOnlyWhenANoteIsLong(t *testing.T) {
	long := page(t, "t9")
	short := page(t, "t6")
	assert.Contains(t, keyNames(long), "m")
	assert.NotContains(t, keyNames(short), "m")
}

func page(t *testing.T, id string) *taskpage.Page {
	t.Helper()
	s, _ := work.New(nil).Update(work.Identified{Principal: "owner"})
	s, _ = s.Update(work.Listed{List: api.WorkListResponse{Items: items()}})
	p := taskpage.New(id, &s, &artifacts.Store{}, &comments.Store{}, &diff.Store{}, tuitest.PlainTheme())
	p.Update(tea.WindowSizeMsg{Width: 60, Height: 40})
	return p
}

func keyNames(p *taskpage.Page) []string {
	var out []string
	for _, b := range p.Keys().ShortHelp() {
		out = append(out, b.Help().Key)
	}
	return out
}
