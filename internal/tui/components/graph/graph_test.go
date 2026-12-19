package graph_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/components/graph"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func task(id, status string, after ...string) api.WorkItem {
	return api.WorkItem{ID: id, Title: "Task " + id, Status: status, After: after}
}

func ids(tasks []api.WorkItem) (out []string) {
	for _, t := range tasks {
		out = append(out, t.ID)
	}
	return out
}

func never(string) bool { return false }

func lines(s string) []string { return strings.Split(s, "\n") }

func TestOrderPutsBlockersFirstAndKeepsTheRestInOrder(t *testing.T) {
	got := graph.Order([]api.WorkItem{task("d", "open", "b", "c"), task("b", "open", "a"), task("c", "open", "a"), task("a", "closed")})
	assert.Equal(t, []string{"a", "b", "c", "d"}, ids(got))
}

func TestTasksWithNoDependenciesGoClosedThenInProgressThenBlocked(t *testing.T) {
	got := graph.Order([]api.WorkItem{task("a", "blocked"), task("b", "open"), task("c", "in_progress"), task("d", "closed"), task("e", "open", "a")})
	assert.Equal(t, []string{"d", "c", "a", "b", "e"}, ids(got))
}

func TestAClosedBlockerIsNotWaitedOn(t *testing.T) {
	assert.Empty(t, graph.Waiting([]api.WorkItem{task("a", "closed"), task("b", "open", "a")}, task("b", "open", "a")))
}

func TestATaskThatNeedsMeSaysSoWhereTheDateGoes(t *testing.T) {
	tasks := graph.Order([]api.WorkItem{task("a", "in_progress")})
	got := ansi.Strip(graph.Draw(tuitest.PlainTheme(), tasks, "a", 40, func(id string) bool { return id == "a" }, nil, nil))
	assert.Equal(t, "▍ ●   Task a                 ◆ needs you", lines(got)[0])
}

func TestACardShowsRoleDateAndDescriptionLine(t *testing.T) {
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	it := task("a", "closed")
	it.Assignee, it.ClosedAt, it.Description = "ws.designer", &at, "\nFirst line.\nSecond."
	got := ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{it}, "", 50, never, nil, nil))
	assert.Equal(t, []string{
		"  ✓   Task a  designer                       Dec 8",
		"  │   First line.",
		"  │",
		"  │",
		"  ◇   Goal done",
	}, lines(got))
}

func TestTheMarkIsFilledForTheSelectedTaskAndEmptyOtherwise(t *testing.T) {
	got := ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{task("a", "open")}, "a", 30, never, nil, nil))
	assert.Contains(t, got, "●   Task a")
	got = ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{task("a", "open")}, "", 30, never, nil, nil))
	assert.Contains(t, got, "○   Task a")
}

type arms struct{ up, down, left, right bool }

var glyphs = map[rune]arms{
	'│': {up: true, down: true}, '─': {left: true, right: true},
	'└': {up: true, right: true}, '╮': {left: true, down: true}, '╭': {right: true, down: true}, '╯': {left: true, up: true},
	'├': {up: true, down: true, right: true}, '┤': {up: true, down: true, left: true},
	'┬': {left: true, right: true, down: true}, '┴': {left: true, right: true, up: true},
	'┼': {up: true, down: true, left: true, right: true}, '╪': {up: true, down: true, left: true, right: true},
	'✓': {up: true, down: true}, '●': {up: true, down: true}, '○': {up: true, down: true}, '◇': {up: true, down: true},
}

func isMark(r rune) bool { return strings.ContainsRune("✓●○", r) }

// follows reports whether a line runs through the drawn glyphs from the mark at from to the mark at to. A line goes
// down the column of its task, optionally across one row to the column of the task waiting on it, and down that
// column. It goes straight over a ╪, turns down at a junction, and never goes through another task's mark.
func follows(grid [][]rune, from, to [2]int) bool {
	at := func(r, c int) rune {
		if r < 0 || r >= len(grid) || c < 0 || c >= len(grid[r]) {
			return ' '
		}
		return grid[r][c]
	}
	has := func(r, c int, enter, exit string) bool {
		a, ok := glyphs[at(r, c)]
		if !ok {
			return false
		}
		sides := map[string]bool{"up": a.up, "down": a.down, "left": a.left, "right": a.right}
		return sides[enter] && sides[exit]
	}
	var down func(r, c int) bool
	down = func(r, c int) bool {
		r++
		if !has(r, c, "up", "up") {
			return false
		}
		if r == to[0] && c == to[1] {
			return true
		}
		if ch := at(r, c); isMark(ch) || ch == '◇' {
			return false
		}
		return has(r, c, "up", "down") && down(r, c)
	}
	across := func(r, c, step int) bool {
		enter, exit := "left", "right"
		if step < 0 {
			enter, exit = "right", "left"
		}
		for c += step; ; c += step {
			ch := at(r, c)
			if !has(r, c, enter, enter) {
				return false
			}
			if ch != '╪' && has(r, c, enter, "down") && down(r, c) {
				return true
			}
			if ch == '╪' || has(r, c, enter, exit) {
				if !has(r, c, enter, exit) {
					return false
				}
				continue
			}
			return false
		}
	}
	r, c := from[0], from[1]
	for {
		r++
		if !has(r, c, "up", "up") {
			return false
		}
		if r == to[0] && c == to[1] {
			return true
		}
		if isMark(at(r, c)) || at(r, c) == '◇' {
			return false
		}
		if at(r, c) != '╪' && (has(r, c, "up", "right") && across(r, c, 1) || has(r, c, "up", "left") && across(r, c, -1)) {
			return true
		}
		if !has(r, c, "up", "down") {
			return false
		}
	}
}

func marks(grid [][]rune, ordered []api.WorkItem) map[string][2]int {
	out := map[string][2]int{}
	for r, line := range grid {
		for c, ch := range line {
			if !isMark(ch) {
				continue
			}
			rest := strings.TrimLeft(string(line[c+1:]), " │─")
			for _, t := range ordered {
				if rest == t.Title || strings.HasPrefix(rest, t.Title+" ") {
					out[t.ID] = [2]int{r, c}
				}
			}
			break
		}
	}
	return out
}

func assertRail(t *testing.T, want []string, tasks ...api.WorkItem) {
	t.Helper()
	got := checkRail(t, tasks...)
	assert.Equal(t, want, got)
}

// checkRail draws the tasks and fails when a blocker's line does not reach its task, or when a line reaches a task
// that does not wait on it; it returns the drawn lines.
func checkRail(t *testing.T, tasks ...api.WorkItem) []string {
	t.Helper()
	ordered := graph.Order(tasks)
	got := lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), ordered, "", 100, never, nil, nil)))
	var grid [][]rune
	for _, l := range got {
		grid = append(grid, []rune(l))
	}
	at := marks(grid, ordered)
	for i, task := range ordered {
		for _, b := range ordered[:i] {
			related := b.ID != task.ID && slices.Contains(task.After, b.ID)
			assert.Equal(t, related, follows(grid, at[b.ID], at[task.ID]), "line from %s to %s: want %v", b.ID, task.ID, related)
		}
	}
	return got
}

// railWidth is the number of columns the rail takes: the Goal done row starts after the bar, the rail and a gap.
func railWidth(lines []string) int {
	last := []rune(lines[len(lines)-1])
	return (slices.Index(last, 'G') - 4) / 2
}

func tasksNamed(n int, name func(i int) string, after func(i int) []string, status string) (out []api.WorkItem) {
	for i := range n {
		out = append(out, task(name(i), status, after(i)...))
	}
	return out
}

func TestALongChainStaysOneColumn(t *testing.T) {
	tasks := tasksNamed(60, func(i int) string { return fmt.Sprintf("c%02d", i) }, func(i int) []string {
		if i == 0 {
			return nil
		}
		return []string{fmt.Sprintf("c%02d", i-1)}
	}, "open")
	assert.Equal(t, 1, railWidth(checkRail(t, tasks...)))
}

func TestAWideFanOutAndAChainAfterItKeepTheRailAsWideAsTheFanOut(t *testing.T) {
	var tasks []api.WorkItem
	tasks = append(tasks, task("root", "closed"))
	var ids []string
	for i := range 20 {
		id := fmt.Sprintf("f%02d", i)
		ids = append(ids, id)
		tasks = append(tasks, task(id, "open", "root"))
	}
	tasks = append(tasks, task("join", "open", ids...))
	prev := "join"
	for i := range 40 {
		id := fmt.Sprintf("c%02d", i)
		tasks = append(tasks, task(id, "open", prev))
		prev = id
	}
	assert.LessOrEqual(t, railWidth(checkRail(t, tasks...)), 20)
}

func TestAChainIsOneColumnDownToGoalDone(t *testing.T) {
	assertRail(t, []string{
		"  ✓   Task a",
		"  │",
		"  │",
		"  ○   Task b",
		"  │",
		"  │",
		"  ◇   Goal done",
	}, task("a", "closed"), task("b", "open", "a"))
}

func TestARootStartsItsColumnAtItsMark(t *testing.T) {
	assertRail(t, []string{
		"  ○     Task a",
		"  │",
		"  └─╮",
		"  ○ │   Task b",
		"  │ │",
		"  │ │",
		"  │ ○   Task c",
		"  │ │   blocked by Task a   unblocks goal done",
		"  │ │",
		"  ├─╯",
		"  ◇     Goal done",
	}, task("a", "open"), task("b", "open"), task("c", "open", "a"))
}

func TestACycleDrawsOneLineAndDoesNotLoop(t *testing.T) {
	assertRail(t, []string{
		"  ○   Task a",
		"  │   blocked by Task b   unblocks Task b",
		"  │",
		"  │",
		"  ○   Task b",
		"  │   blocked by Task a   unblocks Task a",
		"  │",
		"  │",
		"  ◇   Goal done",
	}, task("a", "open", "b"), task("b", "open", "a"))
}

func TestATaskThatWaitsOnItselfIsNotBlockedByItself(t *testing.T) {
	assertRail(t, []string{
		"  ○   Task a",
		"  │",
		"  │",
		"  ◇   Goal done",
	}, task("a", "open", "a"))
}

func TestDiamondKeepsTheLineFromEachBlockerToItsTask(t *testing.T) {
	assertRail(t, []string{
		"  ✓     Task a",
		"  │",
		"  ├─╮",
		"  ○ │   Task b",
		"  │ │",
		"  │ │",
		"  │ ○   Task c",
		"  │ │",
		"  ├─╯",
		"  ○     Task d",
		"  │     blocked by Task b, Task c   unblocks goal done",
		"  │",
		"  │",
		"  ◇     Goal done",
	}, task("a", "closed"), task("b", "open", "a"), task("c", "open", "a"), task("d", "open", "b", "c"))
}

func TestFanOutForksEveryTaskOutOfTheOneBelowItsCard(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  │",
		"  ├─┬─╮",
		"  ○ │ │   Task b",
		"  │ │ │",
		"  │ │ │",
		"  │ ○ │   Task c",
		"  │ │ │",
		"  │ │ │",
		"  │ │ ○   Task d",
		"  │ │ │",
		"  ├─┴─╯",
		"  ◇       Goal done",
	}, task("a", "closed"), task("b", "open", "a"), task("c", "open", "a"), task("d", "open", "a"))
}

func TestABlockerAndAnIndependentTaskBothReachTheTaskAfterThem(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  │",
		"  └─╮",
		"  ✓ │     Task b",
		"  │ │",
		"  ├─╪─╮",
		"  ├─┤ │",
		"  │ ○ │   Task c",
		"  │ │ │",
		"  │ │ │",
		"  ○ │ │   Task d",
		"  │ │ │",
		"  │ │ │",
		"  │ │ ○   Task e",
		"  │ │ │",
		"  ├─┴─╯",
		"  ◇       Goal done",
	}, task("a", "closed"), task("b", "closed"), task("c", "open", "a", "b"), task("d", "open", "b"), task("e", "open", "b"))
}

func TestSeveralBlockersWhoseColumnMovedOnEachKeepALine(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  │",
		"  ├─╮",
		"  ✓ │     Task b",
		"  │ │",
		"  ├─╪─╮",
		"  ├─┤ │",
		"  │ ○ │   Task c",
		"  │ │ │",
		"  │ │ │",
		"  ○ │ │   Task d",
		"  │ │ │",
		"  │ │ │",
		"  │ │ ○   Task e",
		"  │ │ │",
		"  ├─┴─╯",
		"  ◇       Goal done",
	}, task("a", "closed"), task("b", "closed", "a"), task("c", "open", "a", "b"), task("d", "open", "b"), task("e", "open", "b"))
}

func TestALaterBlockerDoesNotCutTheLineOfAnEarlierOne(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  │",
		"  └─┬─╮",
		"  ○ │ │   Task x",
		"  │ │ │",
		"  └─╪─┤",
		"    ○ │   Task b",
		"    │ │",
		"    │ │",
		"    │ ○   Task c",
		"    │ │   blocked by Task x   unblocks goal done",
		"    │ │",
		"    ├─╯",
		"    ◇     Goal done",
	}, task("a", "closed"), task("x", "open"), task("b", "open", "a"), task("c", "open", "x", "a"))
}

func TestTwoBlockersWithTasksBetweenEachKeepALine(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  │",
		"  └─┬─╮",
		"  ○ │ │   Task x",
		"  │ │ │",
		"  ├─╪─┤",
		"  │ ○ │   Task b",
		"  │ │ │",
		"  │ │ │",
		"  ○ │ │   Task y",
		"  │ │ │   blocked by Task x   unblocks goal done",
		"  │ │ │",
		"  │ │ │",
		"  │ │ ○   Task c",
		"  │ │ │   blocked by Task x   unblocks goal done",
		"  │ │ │",
		"  ├─┴─╯",
		"  ◇       Goal done",
	}, task("a", "closed"), task("x", "open"), task("b", "open", "a"), task("y", "open", "x"), task("c", "open", "a", "x"))
}

func TestTheRailCheckSeesAJunctionWhereTwoUnrelatedLinesCross(t *testing.T) {
	rail := []string{
		"  ✓       Task a",
		"  └─┬─╮",
		"  ○ │ │   Task x",
		"  ├─┼─┤",
		"  │ ○ │   Task b",
	}
	var grid [][]rune
	for _, l := range rail {
		grid = append(grid, []rune(l))
	}
	assert.True(t, follows(grid, [2]int{2, 2}, [2]int{4, 4}), "x seems to reach b through the ┼")
}

func TestACardNamesWhatItIsBlockedByOnlyWhileItIsOpenAndWaits(t *testing.T) {
	blocked := func(tasks ...api.WorkItem) string { return strings.Join(draw(tasks...), "\n") }
	assert.Contains(t, blocked(task("a", "open"), task("b", "open", "a")), "blocked by Task a")
	assert.NotContains(t, blocked(task("a", "closed"), task("b", "open", "a")), "blocked by")
	assert.NotContains(t, blocked(task("a", "open"), task("b", "closed", "a")), "blocked by")
}

func draw(tasks ...api.WorkItem) []string {
	return lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), graph.Order(tasks), "", 100, never, nil, nil)))
}

func TestCardTextBelowTheTitleWrapsToTheWidthLeftOfTheDate(t *testing.T) {
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	long := "Grants scoped to owned subtrees, and approval can be delegated on subtrees only, never upward."
	a, b := task("a", "in_progress"), task("b", "open", "a")
	a.ClosedAt, a.Description = &at, long
	b.ClosedAt, b.Description = &at, long
	b.Title = "Permission messages for every refusal"
	for _, w := range []int{70, 44} {
		got := lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), graph.Order([]api.WorkItem{a, b}), "", w, never, nil, nil)))
		dateCol := -1
		for _, l := range got {
			assert.LessOrEqual(t, ansi.StringWidth(l), w, "width %d: %q", w, l)
			if i := strings.Index(l, "Dec 8"); i >= 0 {
				dateCol = ansi.StringWidth(l[:i])
				assert.Equal(t, w, ansi.StringWidth(l), "the date stays right-aligned at width %d", w)
			}
		}
		assert.Positive(t, dateCol, "width %d", w)
		for _, l := range got {
			if !strings.Contains(l, "Dec 8") {
				assert.LessOrEqual(t, ansi.StringWidth(l), dateCol-1, "width %d: text runs into the date column: %q", w, l)
			}
		}
		var text []string
		for _, l := range got {
			if r := []rune(l); len(r) > 6 {
				text = append(text, string(r[6:]))
			}
		}
		words := strings.Join(strings.Fields(strings.Join(text, " ")), " ")
		assert.Contains(t, words, "Grants scoped to owned", "width %d", w)
		assert.Contains(t, words, "…", "width %d", w)
		assert.NotContains(t, words, "never upward", "width %d", w)
		assert.Contains(t, words, "blocked by Task a unblocks goal done", "width %d", w)
	}
}

func TestCardStylesFollowTheMockup(t *testing.T) {
	th := tuitest.Theme()
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	a, b := task("a", "in_progress"), task("b", "open", "a")
	a.Assignee, a.ClosedAt, a.Description = "ws.designer", &at, "A description."
	out := graph.Draw(th, []api.WorkItem{a, b}, "a", 80, never, nil, nil)
	style := func(role theme.Role, text string) string { return th.Fg(role).Render(text) }
	for _, want := range []string{
		th.Bold(theme.RoleTextStrong).Render("Task a"),
		style(theme.RoleTextMuted, "designer"),
		style(theme.RoleTextMuted, "Dec 8"),
		style(theme.RoleTextSecondary, "A description."),
		style(theme.RoleTextMuted, "Task b"),
		style(theme.RoleTextMuted, "blocked by ") + style(theme.RoleText, "Task a") + style(theme.RoleTextMuted, "   unblocks ") + style(theme.RoleText, "goal done"),
		style(theme.RoleBrand, "●"),
		style(theme.RoleTextMuted, "○"),
	} {
		assert.Contains(t, out, want)
	}
}

func TestCardTitleIsStrongBoldWhenSelectedOrNeedingYouAndMutedWhileWaiting(t *testing.T) {
	th := tuitest.Theme()
	a, b, c := task("a", "in_progress"), task("b", "open", "a"), task("c", "open")
	tasks := []api.WorkItem{a, b, c}
	out := graph.Draw(th, tasks, "c", 80, never, nil, nil)
	assert.Contains(t, out, th.Fg(theme.RoleTextStrong).Render("Task a"))
	assert.Contains(t, out, th.Fg(theme.RoleTextMuted).Render("Task b"))
	assert.Contains(t, out, th.Bold(theme.RoleTextStrong).Render("Task c"))
	out = graph.Draw(th, tasks, "", 80, func(id string) bool { return id == "a" || id == "b" }, nil, nil)
	assert.Contains(t, out, th.Bold(theme.RoleTextStrong).Render("Task a"))
	assert.Contains(t, out, th.Bold(theme.RoleTextStrong).Render("Task b"))
	assert.Contains(t, graph.Draw(th, tasks, "b", 80, never, nil, nil), th.Bold(theme.RoleTextMuted).Render("Task b"))
	a.Status = "closed"
	assert.Contains(t, graph.Draw(th, []api.WorkItem{a, b}, "", 80, never, nil, nil), th.Fg(theme.RoleTextStrong).Render("Task b"))
}

func TestTheTitleIsDrawnInTextStrongOfAThemeFileLoadedLikeTheTUI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"name":"moonblast","base":"dark","tokens":{"text":"#a6accd","muted":"#8a90ac","text-strong":"#d3d5e6","text-secondary":"#8a90ac","text-muted":"#8a90ac","brand":"#fcc5e9","unknown-token":"#ffffff"}}`), 0o600))
	file, _ := config.LoadTheme(path)
	th := theme.New(file, true, false)
	a, b := task("a", "open"), task("b", "open", "a")
	out := graph.Draw(th, []api.WorkItem{a, b}, "a", 60, never, nil, nil)
	assert.Contains(t, out, "\x1b[1;38;2;211;213;230mTask a\x1b[m")
	assert.Contains(t, out, "\x1b[38;2;138;144;172mTask b\x1b[m")
	a.Description = "desc"
	assert.Contains(t, graph.Draw(th, []api.WorkItem{a}, "", 60, never, nil, nil), "\x1b[38;2;211;213;230mTask a\x1b[m")
}

func TestASentBackReasonIsCappedAtTwoLinesEndingInAnEllipsis(t *testing.T) {
	a := task("a", "open")
	a.Notes = "Sent back by ws.reviewer: " + strings.Repeat("word ", 60)
	got := lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{a}, "", 50, never, nil, nil)))
	assert.Len(t, got[1:len(got)-3], 2, "%q", got)
	assert.Contains(t, got[1], "↺ sent back: word")
	assert.True(t, strings.HasSuffix(got[2], "…"), "%q", got[2])
	a.Notes = "Sent back by ws.reviewer: short reason"
	assert.NotContains(t, strings.Join(draw(a), "\n"), "…")
}

func TestADescriptionIsOneLineEndingInAnEllipsisWhenCut(t *testing.T) {
	long := "Grants scoped to owned subtrees, and approval can be delegated on subtrees only, never upward, and never past the goal."
	short := "Grants scoped to owned subtrees."
	for _, w := range []int{60, 30} {
		a := task("a", "open")
		a.Description = long
		got := lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{a}, "", w, never, nil, nil)))
		assert.Len(t, got[1:len(got)-3], 1, "width %d: %q", w, got)
		assert.True(t, strings.HasSuffix(got[1], "…"), "width %d: %q", w, got[1])
		assert.LessOrEqual(t, ansi.StringWidth(got[1]), w)
		assert.True(t, strings.HasPrefix(strings.Join(strings.Fields(got[1]), " "), "│ Grants scoped to"), "width %d: %q", w, got)
	}
	a := task("a", "open")
	a.Description = short
	got := strings.Join(lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{a}, "", 60, never, nil, nil))), "\n")
	assert.Contains(t, got, short)
	assert.NotContains(t, got, "…")
}

func TestACardShowsTheLastSentBackReasonFromItsNotes(t *testing.T) {
	a := task("a", "in_progress")
	a.Notes = "Handed over.\nSent back by person:eleonora: first reason\nWorked on it.\nSent back by ws.reviewer: token cached: past session end."
	got := strings.Join(draw(a), "\n")
	assert.Contains(t, got, "↺ sent back: token cached: past session end.")
	assert.NotContains(t, got, "first reason")
	for _, notes := range []string{"", "Handed over.", "Sent back by someone", "I Sent back by x: no"} {
		a.Notes = notes
		assert.NotContains(t, strings.Join(draw(a), "\n"), "sent back", "notes %q", notes)
	}
}

func TestASentBackReasonWrapsWithItsLabel(t *testing.T) {
	a := task("a", "open")
	a.Notes = "Sent back by ws.reviewer: " + strings.Repeat("word ", 20)
	got := draw(a)
	assert.Contains(t, got[1], "↺ sent back: word")
	assert.Greater(t, len(got), 3)
}

func TestAClosedTaskShowsWhoApprovedItAndWhen(t *testing.T) {
	at := time.Date(2026, 12, 11, 15, 4, 0, 0, time.Local)
	a, b, c := task("a", "closed"), task("b", "closed"), task("c", "open")
	a.CloseReason, a.ClosedAt = "approved by ws.reviewer", &at
	b.CloseReason, b.ClosedAt = "approved by person:eleonora: looks right", &at
	c.CloseReason = "approved by ws.reviewer"
	assert.Contains(t, strings.Join(draw(a), "\n"), "approved by reviewer · Fri 11 Dec")
	got := strings.Join(draw(b), "\n")
	assert.Contains(t, got, "approved by you · Fri 11 Dec")
	assert.NotContains(t, got, "looks right")
	assert.NotContains(t, strings.Join(draw(c), "\n"), "approved by")
	a.CloseReason = "wontfix"
	assert.NotContains(t, strings.Join(draw(a), "\n"), "approved by")
}

func TestSentBackAndApproverLinesFollowTheMockupStyles(t *testing.T) {
	th := tuitest.Theme()
	at := time.Date(2026, 12, 11, 15, 4, 0, 0, time.Local)
	a := task("a", "closed")
	a.Notes, a.CloseReason, a.ClosedAt = "Sent back by ws.reviewer: cached.", "approved by ws.reviewer", &at
	out := graph.Draw(th, []api.WorkItem{a}, "", 80, never, nil, nil)
	assert.Contains(t, out, th.Fg(theme.RoleSentBack).Render("↺ sent back:")+th.Fg(theme.RoleTextSecondary).Render(" cached."))
	assert.Contains(t, out, th.Fg(theme.RoleTextMuted).Render("approved by reviewer · Fri 11 Dec"))
}

func TestArtifactsShareTheApproverLineOrStandAlone(t *testing.T) {
	at := time.Date(2026, 12, 11, 15, 4, 0, 0, time.Local)
	a, b := task("a", "closed"), task("b", "open")
	a.CloseReason, a.ClosedAt = "approved by ws.reviewer", &at
	names := func(id string) []string {
		return map[string][]string{"a": {"model.md", "plan.md"}, "b": {"notes.md"}}[id]
	}
	got := strings.Join(lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), graph.Order([]api.WorkItem{a, b}), "", 80, never, names, nil))), "\n")
	assert.Contains(t, got, "approved by reviewer · Fri 11 Dec   ▤ model.md +1\n")
	assert.Contains(t, got, "│   ▤ notes.md")
}

func TestACardHasTwoBlankLinesBeforeTheNextOne(t *testing.T) {
	got := draw(task("a", "open"), task("b", "open"))
	blank := 0
	for _, l := range got[1:] {
		if strings.Contains(l, "Task") {
			break
		}
		blank++
	}
	assert.Equal(t, 2, blank)
}

func TestACardShowsAtMostOneArtifactNameAndHowManyMore(t *testing.T) {
	names := func(n ...string) func(string) []string { return func(string) []string { return n } }
	drawn := func(a func(string) []string) string {
		return ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{task("a", "open")}, "", 80, never, a, nil))
	}
	assert.Contains(t, drawn(names("plan.md")), "▤ plan.md")
	assert.NotContains(t, drawn(names("plan.md")), "+")
	got := drawn(names("diff-page-spec.md", "index.html", "phone.html", "utena-hifi.html", "design-language.html"))
	assert.Contains(t, got, "▤ diff-page-spec.md +4")
	assert.NotContains(t, got, "index.html")
	assert.NotContains(t, drawn(names()), "▤")
}
