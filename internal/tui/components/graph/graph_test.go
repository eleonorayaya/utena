package graph_test

import (
	"strings"
	"testing"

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

func TestOrderPutsBlockersFirstAndKeepsTheRestInOrder(t *testing.T) {
	got := graph.Order([]api.WorkItem{task("d", "open", "b", "c"), task("b", "open", "a"), task("c", "open", "a"), task("a", "closed")})
	assert.Equal(t, []string{"a", "b", "c", "d"}, ids(got))
}

func TestTasksWithNoDependenciesGoClosedThenInProgressThenBlocked(t *testing.T) {
	got := graph.Order([]api.WorkItem{task("a", "blocked"), task("b", "open"), task("c", "in_progress"), task("d", "closed"), task("e", "open", "a")})
	assert.Equal(t, []string{"d", "c", "a", "b", "e"}, ids(got))
}

func TestACycleDoesNotLoop(t *testing.T) {
	assert.Len(t, graph.Order([]api.WorkItem{task("a", "open", "b"), task("b", "open", "a")}), 2)
}

func TestDiamondIndentsByDepthAndNamesWhatIsWaitedOn(t *testing.T) {
	tasks := graph.Order([]api.WorkItem{task("a", "closed"), task("b", "in_progress", "a"), task("c", "open", "a"), task("d", "open", "b", "c")})
	got := ansi.Strip(graph.Draw(tuitest.PlainTheme(), tasks, "b", 40, func(string) bool { return false }))
	assert.Equal(t, []string{
		"  Task a                          closed",
		"▸   Task b                   in_progress",
		"    Task c                          open",
		"      Task d               waits on b, c",
	}, lines(got))
}

func TestATaskThatNeedsMeSaysSoInsteadOfItsStatus(t *testing.T) {
	tasks := graph.Order([]api.WorkItem{task("a", "in_progress")})
	got := ansi.Strip(graph.Draw(tuitest.PlainTheme(), tasks, "a", 40, func(id string) bool { return id == "a" }))
	assert.Equal(t, "▸ Task a                     ◆ needs you", got)
}

func TestAClosedBlockerIsNotWaitedOn(t *testing.T) {
	assert.Empty(t, graph.Waiting([]api.WorkItem{task("a", "closed"), task("b", "open", "a")}, task("b", "open", "a")))
}

func lines(s string) []string { return strings.Split(s, "\n") }
