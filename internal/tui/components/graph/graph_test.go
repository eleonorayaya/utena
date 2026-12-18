package graph_test

import (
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

func draw(tasks ...api.WorkItem) []string {
	return lines(ansi.Strip(graph.Draw(tuitest.PlainTheme(), graph.Order(tasks), "", 100, never)))
}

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

func TestDiamondHasALineFromEachBlockerToItsTask(t *testing.T) {
	assert.Equal(t, []string{
		"  ✓         Task a",
		"  └─┬─╮",
		"    ○ │     Task b",
		"    └─┼─╮",
		"      ○ │   Task c",
		"      └─╮",
		"        ○   Task d",
		"        │   blocked by Task b, Task c   unblocks goal done",
		"        │",
		"        ◇   Goal done",
	}, draw(task("a", "closed"), task("b", "open", "a"), task("c", "open", "a"), task("d", "open", "b", "c")))
}

func TestFanOutForksEveryTaskOutOfTheOneBelowItsCard(t *testing.T) {
	assert.Equal(t, []string{
		"  ✓         Task a",
		"  └─┬─┬─╮",
		"    ○ │ │   Task b",
		"    │ │ │",
		"    │ ○ │   Task c",
		"    │ │ │",
		"    │ │ ○   Task d",
		"    ├─┴─╯",
		"    ◇       Goal done",
	}, draw(task("a", "closed"), task("b", "open", "a"), task("c", "open", "a"), task("d", "open", "a")))
}

func TestSeveralBlockersWhoseColumnMovedOnEachKeepALine(t *testing.T) {
	assert.Equal(t, []string{
		"  ✓           Task a",
		"  └─┬─╮",
		"    ✓ │       Task b",
		"    └─┬─┬─╮",
		"      ○ │ │   Task c",
		"      │ │ │",
		"      │ ○ │   Task d",
		"      │ │ │",
		"      │ │ ○   Task e",
		"      ├─┴─╯",
		"      ◇       Goal done",
	}, draw(task("a", "closed"), task("b", "closed", "a"), task("c", "open", "a", "b"), task("d", "open", "b"), task("e", "open", "b")))
}

func TestAFirstBlockerAfterTheRootsStillGetsItsLine(t *testing.T) {
	assert.Equal(t, []string{
		"  ✓         Task a",
		"  └───┬─╮",
		"    ○ │ │   Task x",
		"    └─┼─╮",
		"      ○ │   Task b",
		"      │ │",
		"      │ ○   Task c",
		"      │ │   blocked by Task x   unblocks goal done",
		"      ├─╯",
		"      ◇     Goal done",
	}, draw(task("a", "closed"), task("x", "open"), task("b", "open", "a"), task("c", "open", "x", "a")))
}

func TestTwoBlockersWithTasksBetweenEachKeepALine(t *testing.T) {
	assert.Equal(t, []string{
		"  ✓           Task a",
		"  └───┬───╮",
		"    ○ │   │   Task x",
		"    └─┼─┬─╮",
		"      ○ │ │   Task b",
		"      │ │ │",
		"      │ ○ │   Task y",
		"      │ │ │   blocked by Task x   unblocks goal done",
		"      │ │ │",
		"      │ │ ○   Task c",
		"      │ │ │   blocked by Task x   unblocks goal done",
		"      ├─┴─╯",
		"      ◇       Goal done",
	}, draw(task("a", "closed"), task("x", "open"), task("b", "open", "a"), task("y", "open", "x"), task("c", "open", "a", "x")))
}

func TestAChainRunsDownToGoalDone(t *testing.T) {
	assert.Equal(t, []string{
		"  ✓     Task a",
		"  └─╮",
		"    ○   Task b",
		"    │",
		"    ◇   Goal done",
	}, draw(task("a", "closed"), task("b", "open", "a")))
}

func TestARootStartsItsColumnAtItsMark(t *testing.T) {
	assert.Equal(t, []string{
		"  ○       Task a",
		"  └───╮",
		"    ○ │   Task b",
		"    │ │",
		"    │ ○   Task c",
		"    │ │   blocked by Task a   unblocks goal done",
		"    ├─╯",
		"    ◇     Goal done",
	}, draw(task("a", "open"), task("b", "open"), task("c", "open", "a")))
}

func TestATaskThatWaitsOnItselfIsNotBlockedByItself(t *testing.T) {
	assert.Equal(t, []string{
		"  ○   Task a",
		"  │",
		"  ◇   Goal done",
	}, draw(task("a", "open", "a")))
}

func TestACycleDrawsOneLineAndDoesNotLoop(t *testing.T) {
	assert.Equal(t, []string{
		"  ○     Task a",
		"  │     blocked by Task b   unblocks Task b",
		"  └─╮",
		"    ○   Task b",
		"    │   blocked by Task a   unblocks Task a",
		"    │",
		"    ◇   Goal done",
	}, draw(task("a", "open", "b"), task("b", "open", "a")))
}
