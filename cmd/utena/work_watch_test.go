package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/workspace"
)

var (
	plainList   = []string{"list", "--json", "--limit", "100"}
	openList    = []string{"list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked"}
	readyList   = []string{"ready", "--json", "--limit", "100", "-t", "task"}
	blockedList = []string{"blocked", "--json"}
)

func task(id, status string) string {
	return item(id, "T"+id, "task", status, "", "ut-1", "project:alpha")
}

func taskCells(id, status string) string {
	return id + "\ttask\t" + status + "\t-\talpha\tT" + id + "\n"
}

func createdBy(js, who string) string {
	return strings.TrimSuffix(js, "}") + ",\"created_by\":\"" + who + "\"}"
}

type watching struct {
	t      *testing.T
	p      *projectWorld
	stdout *lockedBuffer
	stderr *lockedBuffer
	cancel context.CancelFunc
	done   chan struct{}
	code   int
}

func (p *projectWorld) watch(args ...string) *watching {
	p.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	w := &watching{t: p.t, p: p, stdout: &lockedBuffer{}, stderr: &lockedBuffer{}, cancel: cancel, done: make(chan struct{})}
	env := p.env
	env.watchInterval = 5 * time.Millisecond
	svc := testServicesOn(&rex.FakeRunner{}, &workspace.FakeFiles{}, p.client)
	go func() {
		w.code = runWithEnvironment(ctx, append([]string{"work", "watch"}, args...), w.stdout, w.stderr, svc, env)
		close(w.done)
	}()
	p.t.Cleanup(func() { w.stop() })
	return w
}

func (w *watching) stop() int {
	w.cancel()
	<-w.done
	return w.code
}

func (w *watching) exited() bool {
	select {
	case <-w.done:
		return true
	default:
		return false
	}
}

func (w *watching) waitOut(want string) {
	w.t.Helper()
	require.Eventually(w.t, func() bool { return w.stdout.String() == want }, testsupport.PatientTimeout, 5*time.Millisecond, "stdout: %q", w.stdout.String())
}

func (w *watching) polls() int { return len(w.p.shim.Calls()) }

func (p *projectWorld) count(verb string) int {
	n := 0
	for _, a := range p.args() {
		if a[4] == verb {
			n++
		}
	}
	return n
}

func (w *watching) afterMorePolls() {
	w.t.Helper()
	before := w.polls()
	require.Eventually(w.t, func() bool { return w.polls() >= before+4 }, testsupport.PatientTimeout, 5*time.Millisecond)
}

func TestWorkWatch_ReadyOnceReturnsAtOnceWhenATaskIsAlreadyReady(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(readyList, list(task("ut-1.1", "open")), "", 0)

	code, stdout, stderr := p.run("work", "watch", "--state", "ready", "--once")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, taskCells("ut-1.1", "open"), stdout)
	assert.Len(t, p.args(), 1)
}

func TestWorkWatch_ReadyOnceWaitsUntilATaskIsReady(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(readyList, "[]", "", 0)
	w := p.watch("--state", "ready", "--once")
	w.afterMorePolls()
	assert.False(t, w.exited())

	p.shim.ReplyWhen(readyList, list(task("ut-1.1", "open")), "", 0)

	require.Eventually(t, w.exited, testsupport.PatientTimeout, 5*time.Millisecond)
	assert.Equal(t, 0, w.stop())
	assert.Equal(t, taskCells("ut-1.1", "open"), w.stdout.String())
	assert.GreaterOrEqual(t, w.polls(), 2)
}

func TestWorkWatch_StreamPrintsNewAndChangedItemsOnly(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(openList, list(task("ut-1.1", "open")), "", 0)
	w := p.watch()
	w.afterMorePolls()
	w.waitOut("")

	p.shim.ReplyWhen(openList, list(task("ut-1.1", "open"), task("ut-1.2", "open")), "", 0)
	w.waitOut(taskCells("ut-1.2", "open"))
	w.afterMorePolls()
	w.waitOut(taskCells("ut-1.2", "open"))

	p.shim.ReplyWhen(openList, list(task("ut-1.1", "in_progress"), task("ut-1.2", "open")), "", 0)
	w.waitOut(taskCells("ut-1.2", "open") + taskCells("ut-1.1", "in_progress"))

	p.shim.ReplyWhen(openList, list(item("ut-1.1", "T", "task", "in_progress", "ws.impl", "ut-1", "project:alpha"), task("ut-1.2", "open")), "", 0)
	require.Eventually(t, func() bool { return strings.Count(w.stdout.String(), "\n") == 3 }, testsupport.PatientTimeout, 5*time.Millisecond)

	p.shim.ReplyWhen(openList, list(item("ut-1.1", "T", "task", "in_progress", "ws.impl", "ut-1", "project:alpha", "b", "a"), task("ut-1.2", "open")), "", 0)
	require.Eventually(t, func() bool { return strings.Count(w.stdout.String(), "\n") == 4 }, testsupport.PatientTimeout, 5*time.Millisecond)
	p.shim.ReplyWhen(openList, list(item("ut-1.1", "T", "task", "in_progress", "ws.impl", "ut-1", "project:alpha", "a", "b"), task("ut-1.2", "open")), "", 0)
	w.afterMorePolls()
	assert.Equal(t, 4, strings.Count(w.stdout.String(), "\n"))
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_ReadyStreamPrintsTheFirstPollAndThenOnlyNewTasks(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(readyList, list(task("ut-1.1", "open")), "", 0)
	w := p.watch("--state", "ready")
	w.waitOut(taskCells("ut-1.1", "open"))
	w.afterMorePolls()
	w.waitOut(taskCells("ut-1.1", "open"))

	p.shim.ReplyWhen(readyList, list(task("ut-1.1", "open"), task("ut-1.2", "open")), "", 0)

	w.waitOut(taskCells("ut-1.1", "open") + taskCells("ut-1.2", "open"))
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_BlockedFirstPollOnlyRecordsABaseline(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(blockedList, list(task("ut-1.1", "open")), "", 0)
	w := p.watch("--state", "blocked")
	w.afterMorePolls()
	w.waitOut("")

	p.shim.ReplyWhen(blockedList, list(task("ut-1.1", "open"), task("ut-1.3", "open")), "", 0)

	w.waitOut(taskCells("ut-1.3", "open"))
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_ClosedReportsAVanishedItemOnlyWhenItIsClosed(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		status string
		want   string
	}{
		"closed":      {"closed", taskCells("ut-1.1", "closed")},
		"in progress": {"in_progress", ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.shim.ReplyFor("show", list(task("ut-1.1", tc.status)), "", 0)
			p.shim.ReplyFor("children", "[]", "", 0)
			p.shim.ReplyWhen(openList, list(task("ut-1.1", "open"), task("ut-1.2", "open")), "", 0)
			w := p.watch("--state", "closed")
			w.afterMorePolls()
			w.waitOut("")

			p.shim.ReplyWhen(openList, list(task("ut-1.2", "open")), "", 0)

			require.Eventually(t, func() bool { return p.count("show") >= 1 }, testsupport.PatientTimeout, 5*time.Millisecond)
			w.afterMorePolls()
			w.waitOut(tc.want)
			assert.Equal(t, 5, w.stop())
		})
	}
}

func TestWorkWatch_JSONIsOneLinePerPollWithTheChangedItemsOnly(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	first := `{"items":[{"id":"ut-1.1","title":"Tut-1.1","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[]}]}` + "\n"
	second := `{"items":[{"id":"ut-1.2","title":"Tut-1.2","type":"task","status":"open","projects":["alpha"],"tags":[],"parent":"ut-1","after":[]}]}` + "\n"
	p.shim.ReplyWhen(readyList, list(task("ut-1.1", "open")), "", 0)
	w := p.watch("--state", "ready", "--json")
	w.waitOut(first)

	p.shim.ReplyWhen(readyList, list(task("ut-1.1", "open"), task("ut-1.2", "open")), "", 0)

	w.waitOut(first + second)
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_CreatorKeepsTheItemsABdActorMade(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(readyList, list(createdBy(task("ut-1.1", "open"), "ws.impl"), createdBy(task("ut-1.2", "open"), "owner"), task("ut-1.3", "open")), "", 0)

	code, stdout, stderr := p.run("work", "watch", "--state", "ready", "--once", "--creator", "ws.impl")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, taskCells("ut-1.1", "open"), stdout)
}

func TestWorkWatch_MineReadyWakesForTasksTheAgentCouldTake(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team("role:x")
	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, list(task("ut-1.1", "open")), "", 0)

	code, stdout, stderr := p.runAs("ws", "impl", "work", "watch", "--mine", "--state", "ready", "--once", "--tag", "role:y")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, taskCells("ut-1.1", "open"), stdout)
	assert.ElementsMatch(t, [][]string{
		p.call("ws.impl", "ready", "--parent", "ut-1", "-t", "task", "--json", "--limit", "100", "-l", "role:y", "-l", "role:x", "--readonly"),
		p.call("ws.impl", "ready", "--assignee", "ws.impl", "-t", "task", "--json", "--limit", "100", "-l", "role:y", "-l", "role:x", "--readonly"),
	}, p.args())
}

func TestWorkWatch_AnAgentWithNoGoalsIsToldOnceAndKeepsPolling(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.team()
	w := p.watchAs("ws", "impl", "--state", "ready")
	require.Eventually(t, func() bool { return w.stderr.String() != "" }, testsupport.PatientTimeout, 5*time.Millisecond)
	assert.Never(t, func() bool { return strings.Count(w.stderr.String(), "\n") > 1 || w.exited() }, 100*time.Millisecond, 5*time.Millisecond)

	p.give("ws", "ut-1", "alpha")
	p.shim.ReplyWhen([]string{"ready", "--parent", "ut-1"}, list(task("ut-1.1", "open")), "", 0)

	w.waitOut(taskCells("ut-1.1", "open"))
	assert.Equal(t, "utena: work watch: no goals are given to workspace ws\n", w.stderr.String())
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_ACancelWhileARequestIsBlockedExitsFive(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.BlockUntilKilled()
	w := p.watch()
	require.Eventually(t, func() bool { return w.polls() >= 1 }, testsupport.PatientTimeout, 5*time.Millisecond)

	assert.Equal(t, 5, w.stop())
	assert.Empty(t, w.stdout.String())
}

func TestWorkWatch_UsageErrors(t *testing.T) {
	t.Parallel()
	tests := map[string][]string{
		"ready and blocked":         {"--ready", "--blocked"},
		"blocked and mine":          {"--state", "blocked", "--mine"},
		"closed and ready":          {"--closed", "--ready"},
		"closed and mine":           {"--state", "closed", "--mine"},
		"mine and ready and closed": {"--mine", "--ready", "--closed"},
		"an empty creator":          {"--creator", ""},
		"a bad tag":                 {"--tag", "project:x"},
		"an operand":                {"ut-1"},
		"the owner mine and ready":  {"--mine", "--state", "ready", "--once"},
		"no tags mine and ready":    {"--mine", "--state", "ready", "--once", "-w", "ws", "--as", "impl"},
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			p.team()
			p.give("ws", "ut-1", "alpha")

			code, stdout, _ := p.runTable(append([]string{"work", "watch"}, args...)...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
		})
	}
}

func TestWorkWatch_AssigneeFirstPollMatchesAreEvents(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--mine"}, {"--assignee", "me"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			p := newProjectWorld(t, "host-a")
			mine := append(append([]string{}, plainList...), "--assignee", "owner")
			p.shim.ReplyWhen(mine, list(task("ut-1.1", "in_progress")), "", 0)
			w := p.watch(args...)
			w.waitOut(taskCells("ut-1.1", "in_progress"))
			w.afterMorePolls()
			w.waitOut(taskCells("ut-1.1", "in_progress"))

			p.shim.ReplyWhen(mine, list(task("ut-1.1", "in_progress"), task("ut-1.2", "in_progress")), "", 0)

			w.waitOut(taskCells("ut-1.1", "in_progress") + taskCells("ut-1.2", "in_progress"))
			assert.Equal(t, 5, w.stop())
		})
	}
}

func TestWorkWatch_AssigneeLeavesOutATaskMarkedDoneAndWakesForANewTaskOrASendBack(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	mine := append(append([]string{}, plainList...), "--assignee", "owner")
	marked := item("ut-1.1", "Tut-1.1", "task", "in_progress", "", "ut-1", "project:alpha", "utena:done")
	p.shim.ReplyWhen(mine, list(marked), "", 0)
	w := p.watch("--assignee", "me")
	w.afterMorePolls()
	w.waitOut("")

	p.shim.ReplyWhen(mine, list(marked, task("ut-1.2", "in_progress")), "", 0)
	w.waitOut(taskCells("ut-1.2", "in_progress"))

	p.shim.ReplyWhen(mine, list(task("ut-1.1", "in_progress"), task("ut-1.2", "in_progress")), "", 0)
	w.waitOut(taskCells("ut-1.2", "in_progress") + taskCells("ut-1.1", "in_progress"))
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_AssigneeWithStateDoneFirstPollOnlyRecordsABaseline(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(task("ut-1.1", "in_progress")), "", 0)
	w := p.watch("--assignee", "me", "--state", "done")
	w.afterMorePolls()
	w.waitOut("")
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_ApprovalWatchReportsTasksAndAlreadyMarkedGoalsOnly(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	unmarked := item("ut-5", "Gut-5", "epic", "open", "", "", "project:alpha", "utena:approver:owner")
	marked := item("ut-6", "Gut-6", "epic", "open", "", "", "project:alpha", "utena:approver:owner", "utena:done")
	markedTask := item("ut-1.1", "Tut-1.1", "task", "open", "", "ut-1", "project:alpha", "utena:done")
	p.shim.ReplyFor("list", list(unmarked), "", 0)
	w := p.watch("--approver", "me", "--state", "done")
	w.afterMorePolls()
	w.waitOut("")

	p.shim.ReplyFor("list", list(unmarked, markedTask), "", 0)
	w.waitOut("ut-1.1\ttask\topen\t-\talpha\tTut-1.1\n")

	p.shim.ReplyFor("list", list(unmarked, markedTask, marked), "", 0)
	w.waitOut("ut-1.1\ttask\topen\t-\talpha\tTut-1.1\nut-6\tgoal\topen\t-\talpha\tGut-6\n")
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_CreatorLimitsWhichVanishedItemsAreLookedUp(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", list(task("ut-1.1", "closed")), "", 0)
	p.shim.ReplyFor("children", "[]", "", 0)
	p.shim.ReplyWhen(openList, list(createdBy(task("ut-1.1", "open"), "ws.impl"), createdBy(task("ut-1.2", "open"), "owner")), "", 0)
	w := p.watch("--state", "closed", "--creator", "ws.impl")
	w.afterMorePolls()
	w.waitOut("")

	p.shim.ReplyWhen(openList, "[]", "", 0)

	w.waitOut(taskCells("ut-1.1", "closed"))
	w.afterMorePolls()
	assert.Equal(t, 1, p.count("show"))
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_TheCapNoteIsPrintedOnce(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	var many []string
	for i := range 100 {
		many = append(many, task(fmt.Sprintf("ut-1.%d", i), "open"))
	}
	p.shim.ReplyWhen(openList, list(many...), "", 0)
	w := p.watch()
	require.Eventually(t, func() bool { return w.stderr.String() != "" }, testsupport.PatientTimeout, 5*time.Millisecond)
	w.afterMorePolls()

	assert.Equal(t, "utena: work watch: showing the first 100 items\n", w.stderr.String())
	assert.Equal(t, 5, w.stop())
}

func TestTransientPollError(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		err  error
		want bool
	}{
		"a deadline":          {fmt.Errorf("call the utena server: %w", context.DeadlineExceeded), true},
		"a network error":     {fmt.Errorf("call the utena server: %w", &net.OpError{Op: "dial", Err: errors.New("connection refused")}), true},
		"a server error":      {&api.Error{Status: 500, Category: apperror.Internal}, true},
		"server unavailable":  {&api.Error{Status: 503, Category: apperror.Internal}, true},
		"refused":             {&api.Error{Status: 403, Category: apperror.Forbidden}, false},
		"not found":           {&api.Error{Status: 404, Category: apperror.NotFound}, false},
		"a bad request":       {&api.Error{Status: 400, Category: apperror.Invalid}, false},
		"an expired login":    {&api.Error{Status: 401, Category: apperror.Unauthorized}, false},
		"an unreadable reply": {errors.New("read the utena server's reply: bad"), false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, transientPollError(tc.err))
		})
	}
}

func TestWorkWatch_AHungPollTimesOutIsReportedAndTriedAgain(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.BlockUntilKilled()
	p.env.watchPollTimeout = 50 * time.Millisecond
	w := p.watch()
	require.Eventually(t, func() bool { return strings.Count(w.stderr.String(), "poll failed, trying again in") >= 2 }, testsupport.PatientTimeout, 5*time.Millisecond)
	assert.Contains(t, w.stderr.String(), "deadline exceeded")
	assert.False(t, w.exited())
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_AQuietWatchSaysItIsAlive(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("list", list(task("ut-1.1", "open")), "", 0)
	w := p.watch()
	require.Eventually(t, func() bool { return strings.Count(w.stderr.String(), "still watching, no change in") >= 2 }, testsupport.PatientTimeout, 5*time.Millisecond)
	assert.Empty(t, w.stdout.String())
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_DoneWatchFiresForAnItemThatEntersTheListAfterTheFirstPoll(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	back := item("ut-1.1", "Tut-1.1", "task", "open", "", "ut-1", "project:alpha", "utena:done")
	p.shim.ReplyFor("list", list(), "", 0)
	w := p.watch("--approver", "me", "--state", "done", "--once")
	w.afterMorePolls()
	assert.False(t, w.exited())

	p.shim.ReplyFor("list", list(back), "", 0)
	require.Eventually(t, w.exited, testsupport.PatientTimeout, 5*time.Millisecond)
	assert.Equal(t, 0, w.stop())
	assert.Equal(t, taskCells("ut-1.1", "open"), w.stdout.String())
}

func TestWorkWatch_DoneWatchPrintsNothingForAnItemThatLeavesOrChangesInTheList(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	marked := item("ut-1.1", "Tut-1.1", "task", "open", "", "ut-1", "project:alpha", "utena:done")
	changed := item("ut-1.1", "Tut-1.1", "task", "in_progress", "", "ut-1", "project:alpha", "utena:done")
	p.shim.ReplyFor("list", list(marked), "", 0)
	w := p.watch("--approver", "me", "--state", "done")
	w.afterMorePolls()

	p.shim.ReplyFor("list", list(changed), "", 0)
	w.afterMorePolls()
	p.shim.ReplyFor("list", list(), "", 0)
	w.afterMorePolls()
	w.waitOut("")

	p.shim.ReplyFor("list", list(marked), "", 0)
	w.waitOut(taskCells("ut-1.1", "open"))
	assert.Equal(t, 5, w.stop())
}

func TestWorkWatch_APollThatFailsForGoodEndsTheWatchWithItsExitCode(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyFor("show", "", "no issue found matching ut-1.1", 1)
	p.shim.ReplyWhen(openList, list(task("ut-1.1", "open")), "", 0)
	w := p.watch("--state", "closed")
	w.afterMorePolls()

	p.shim.ReplyWhen(openList, "[]", "", 0)
	require.Eventually(t, w.exited, testsupport.PatientTimeout, 5*time.Millisecond)
	assert.Equal(t, 3, w.stop())
	assert.Empty(t, w.stdout.String())
	assert.NotContains(t, w.stderr.String(), "trying again")
}

func TestWorkWatch_ANoteOnlyChangeIsNotAnEvent(t *testing.T) {
	t.Parallel()
	p := newProjectWorld(t, "host-a")
	p.shim.ReplyWhen(openList, list(timed(task("ut-1.1", "open"), "2026-12-05T01:00:00Z", "2026-12-05T01:00:00Z", "")), "", 0)
	w := p.watch()
	w.afterMorePolls()
	w.waitOut("")

	p.shim.ReplyWhen(openList, list(timed(task("ut-1.1", "open"), "2026-12-05T01:00:00Z", "2026-12-05T02:00:00Z", "")), "", 0)
	w.afterMorePolls()

	w.waitOut("")
	assert.Equal(t, 5, w.stop())
}
