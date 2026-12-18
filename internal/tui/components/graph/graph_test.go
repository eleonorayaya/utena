package graph_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/tui/components/graph"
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
	got := ansi.Strip(graph.Draw(tuitest.PlainTheme(), tasks, "a", 40, func(id string) bool { return id == "a" }))
	assert.Equal(t, "▌ ●   Task a                 ◆ needs you", lines(got)[0])
}

func TestACardShowsRoleDateAndDescriptionLine(t *testing.T) {
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	it := task("a", "closed")
	it.Assignee, it.ClosedAt, it.Description = "ws.designer", &at, "\nFirst line.\nSecond."
	got := ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{it}, "", 50, never))
	assert.Equal(t, []string{
		"  ✓   Task a  designer                       Dec 8",
		"  │   First line.",
		"  │",
		"  ◇   Goal done",
	}, lines(got))
}

func TestTheMarkIsFilledForTheSelectedTaskAndEmptyOtherwise(t *testing.T) {
	got := ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{task("a", "open")}, "a", 30, never))
	assert.Contains(t, got, "●   Task a")
	got = ansi.Strip(graph.Draw(tuitest.PlainTheme(), []api.WorkItem{task("a", "open")}, "", 30, never))
	assert.Contains(t, got, "○   Task a")
}

type arms struct{ up, down, left, right bool }

var glyphs = map[rune]arms{
	'│': {up: true, down: true}, '─': {left: true, right: true},
	'└': {up: true, right: true}, '╮': {left: true, down: true}, '╭': {right: true, down: true}, '╯': {left: true, up: true},
	'├': {up: true, down: true, right: true}, '┤': {up: true, down: true, left: true},
	'┬': {left: true, right: true, down: true}, '┴': {left: true, right: true, up: true},
	'┼': {up: true, down: true, left: true, right: true},
	'✓': {up: true, down: true}, '●': {up: true, down: true}, '○': {up: true, down: true}, '◇': {up: true, down: true},
}

func isMark(r rune) bool { return strings.ContainsRune("✓●○", r) }

// follows reports whether a line runs through the drawn glyphs from the mark at from down to the mark at to, going
// straight across a crossing, a ┼ that is not in the column of the task, and turning only at corners and junctions, and never through another task's mark.
func follows(grid [][]rune, from, to [2]int) bool {
	at := func(p [2]int) rune {
		if p[0] < 0 || p[0] >= len(grid) || p[1] < 0 || p[1] >= len(grid[p[0]]) {
			return ' '
		}
		return grid[p[0]][p[1]]
	}
	type state struct{ pos, dir [2]int }
	dirs := map[[2]int]func(arms) bool{
		{-1, 0}: func(a arms) bool { return a.up }, {1, 0}: func(a arms) bool { return a.down },
		{0, -1}: func(a arms) bool { return a.left }, {0, 1}: func(a arms) bool { return a.right },
	}
	opposite := func(d [2]int) [2]int { return [2]int{-d[0], -d[1]} }
	seen := map[state]bool{}
	var walk func(pos, dir [2]int) bool
	walk = func(pos, dir [2]int) bool {
		next := [2]int{pos[0] + dir[0], pos[1] + dir[1]}
		r := at(next)
		a, ok := glyphs[r]
		if !ok || !dirs[opposite(dir)](a) {
			return false
		}
		if next == to {
			return true
		}
		if isMark(r) || r == '◇' || seen[state{next, dir}] {
			return false
		}
		seen[state{next, dir}] = true
		if r == '┼' && next[1] != to[1] && next[1] != from[1] {
			return walk(next, dir)
		}
		for d, has := range dirs {
			if d != opposite(dir) && has(a) && walk(next, d) {
				return true
			}
		}
		return false
	}
	return walk(from, [2]int{1, 0})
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

// checkRail draws the tasks and fails when a blocker's line does not reach its task; it returns the drawn lines.
func checkRail(t *testing.T, tasks ...api.WorkItem) []string {
	t.Helper()
	ordered := graph.Order(tasks)
	got := lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), ordered, "", 100, never)))
	var grid [][]rune
	for _, l := range got {
		grid = append(grid, []rune(l))
	}
	at := marks(grid, ordered)
	for i, task := range ordered {
		for _, b := range ordered[:i] {
			if b.ID != task.ID && slices.Contains(task.After, b.ID) {
				assert.True(t, follows(grid, at[b.ID], at[task.ID]), "no line from %s to %s", b.ID, task.ID)
			}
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
		"  ○   Task b",
		"  │",
		"  ◇   Goal done",
	}, task("a", "closed"), task("b", "open", "a"))
}

func TestARootStartsItsColumnAtItsMark(t *testing.T) {
	assertRail(t, []string{
		"  ○     Task a",
		"  │",
		"  │ ○   Task b",
		"  │ │",
		"  ○ │   Task c",
		"  │ │   blocked by Task a   unblocks goal done",
		"  ├─╯",
		"  ◇     Goal done",
	}, task("a", "open"), task("b", "open"), task("c", "open", "a"))
}

func TestACycleDrawsOneLineAndDoesNotLoop(t *testing.T) {
	assertRail(t, []string{
		"  ○   Task a",
		"  │   blocked by Task b   unblocks Task b",
		"  │",
		"  ○   Task b",
		"  │   blocked by Task a   unblocks Task a",
		"  │",
		"  ◇   Goal done",
	}, task("a", "open", "b"), task("b", "open", "a"))
}

func TestATaskThatWaitsOnItselfIsNotBlockedByItself(t *testing.T) {
	assertRail(t, []string{
		"  ○   Task a",
		"  │",
		"  ◇   Goal done",
	}, task("a", "open", "a"))
}

func TestDiamondKeepsTheLineFromEachBlockerToItsTask(t *testing.T) {
	assertRail(t, []string{
		"  ✓     Task a",
		"  ├─╮",
		"  │ ○   Task b",
		"  │ │",
		"  ○ │   Task c",
		"  └─┤",
		"    ○   Task d",
		"    │   blocked by Task b, Task c   unblocks goal done",
		"    │",
		"    ◇   Goal done",
	}, task("a", "closed"), task("b", "open", "a"), task("c", "open", "a"), task("d", "open", "b", "c"))
}

func TestFanOutForksEveryTaskOutOfTheOneBelowItsCard(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  ├─┬─╮",
		"  │ ○ │   Task b",
		"  │ │ │",
		"  │ │ ○   Task c",
		"  │ │ │",
		"  ○ │ │   Task d",
		"  ├─┴─╯",
		"  ◇       Goal done",
	}, task("a", "closed"), task("b", "open", "a"), task("c", "open", "a"), task("d", "open", "a"))
}

func TestABlockerAndAnIndependentTaskBothReachTheTaskAfterThem(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  │",
		"  │ ✓     Task b",
		"  ├─┼─╮",
		"  ○ │ │   Task c",
		"  │ │ │",
		"  │ │ ○   Task d",
		"  │ │ │",
		"  │ ○ │   Task e",
		"  ├─┴─╯",
		"  ◇       Goal done",
	}, task("a", "closed"), task("b", "closed"), task("c", "open", "a", "b"), task("d", "open", "b"), task("e", "open", "b"))
}

func TestSeveralBlockersWhoseColumnMovedOnEachKeepALine(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  ├─╮",
		"  │ ✓     Task b",
		"  ├─┼─╮",
		"  ○ │ │   Task c",
		"  │ │ │",
		"  │ │ ○   Task d",
		"  │ │ │",
		"  │ ○ │   Task e",
		"  ├─┴─╯",
		"  ◇       Goal done",
	}, task("a", "closed"), task("b", "closed", "a"), task("c", "open", "a", "b"), task("d", "open", "b"), task("e", "open", "b"))
}

func TestALaterBlockerDoesNotCutTheLineOfAnEarlierOne(t *testing.T) {
	assertRail(t, []string{
		"  ✓       Task a",
		"  ├───╮",
		"  │ ○ │   Task x",
		"  ├─╯ │",
		"  │   ○   Task b",
		"  │   │",
		"  ○   │   Task c",
		"  │   │   blocked by Task x   unblocks goal done",
		"  ├───╯",
		"  ◇       Goal done",
	}, task("a", "closed"), task("x", "open"), task("b", "open", "a"), task("c", "open", "x", "a"))
}

func TestTwoBlockersWithTasksBetweenEachKeepALine(t *testing.T) {
	assertRail(t, []string{
		"  ✓         Task a",
		"  ├───╮",
		"  │ ○ │     Task x",
		"  ├─┴─┼─╮",
		"  │   ○ │   Task b",
		"  │   │ │",
		"  │   │ ○   Task y",
		"  │   │ │   blocked by Task x   unblocks goal done",
		"  │   │ │",
		"  ○   │ │   Task c",
		"  │   │ │   blocked by Task x   unblocks goal done",
		"  ├───┴─╯",
		"  ◇         Goal done",
	}, task("a", "closed"), task("x", "open"), task("b", "open", "a"), task("y", "open", "x"), task("c", "open", "a", "x"))
}
