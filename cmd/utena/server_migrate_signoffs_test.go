package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/work"
)

// fakeStore is a work store in memory that records the writes migrateSignOffs makes.
type fakeStore struct {
	items   []work.Item
	calls   []string
	failing map[string]bool
}

func (f *fakeStore) find(id string) *work.Item {
	for i := range f.items {
		if f.items[i].ID == id {
			return &f.items[i]
		}
	}
	return nil
}

func (f *fakeStore) OpenSet(context.Context, string) ([]work.Item, error) {
	var open []work.Item
	for _, it := range f.items {
		if it.Status != "closed" {
			open = append(open, it)
		}
	}
	return open, nil
}

func (f *fakeStore) AddNote(_ context.Context, who string, it work.Item, note string) error {
	if strings.Contains(it.Notes, note) {
		return nil
	}
	cur := f.find(it.ID)
	cur.Notes += "\n" + note
	f.calls = append(f.calls, who+" note "+it.ID+" -- "+strings.ReplaceAll(note, "\n", " | "))
	return nil
}

func (f *fakeStore) Relabel(_ context.Context, who, id string, add, remove []string) error {
	cur := f.find(id)
	for _, l := range remove {
		cur.Labels = slices.DeleteFunc(cur.Labels, func(x string) bool { return x == l })
		f.calls = append(f.calls, who+" label remove "+id+" "+l)
	}
	if len(add) > 0 {
		cur.Labels = append(cur.Labels, add...)
		f.calls = append(f.calls, who+" label add "+id+" "+strings.Join(add, ","))
	}
	return nil
}

func (f *fakeStore) Close(_ context.Context, who, id, reason string, _ bool) error {
	if f.failing[id] {
		return errors.New("bd said no")
	}
	f.find(id).Status = "closed"
	f.calls = append(f.calls, who+" close "+id+" --reason="+reason)
	return nil
}

func gateItem(id, title, link string, labels ...string) work.Item {
	return work.Item{ID: id, Title: title, Type: "gate", Status: "open", AwaitType: "human", AwaitID: link, Labels: labels}
}

func waitingTask(id, status string, gate string, labels ...string) work.Item {
	return work.Item{
		ID: id, Title: "Task " + id, Type: "task", Status: status, Labels: append([]string{"project:alpha"}, labels...),
		Dependencies: []work.Dependency{{ID: gate, Type: "blocks", Status: "open"}},
	}
}

func signOffFixture() *fakeStore {
	return &fakeStore{items: []work.Item{
		gateItem("g1", "Is the intro right?", "https://a.example/intro", "sign-off"),
		waitingTask("t1", "in_progress", "g1"),
		gateItem("g2", "First question", "", "sign-off"),
		gateItem("g3", "Second question", "", "sign-off"),
		{ID: "t2", Title: "Task t2", Type: "task", Status: "in_progress", Labels: []string{"project:alpha"}, Dependencies: []work.Dependency{{ID: "g2", Type: "blocks"}, {ID: "g3", Type: "blocks"}}},
		gateItem("g4", "Ship it?", "", "sign-off"),
		waitingTask("t3", "open", "g4", "utena:approver:person:bob"),
		gateItem("g5", "Unassigned?", "", "sign-off"),
		waitingTask("t4", "open", "g5"),
		gateItem("g6", "Task is gone", "", "sign-off"),
		{ID: "g7", Title: "Answered", Type: "gate", Status: "closed", Labels: []string{"sign-off"}},
		gateItem("g8", "A plain wait", ""),
		waitingTask("t5", "open", "g8"),
	}}
}

func TestMigrateSignOffs_EveryOpenGateBecomesAnApprovalAndTheGateClosesLast(t *testing.T) {
	t.Parallel()
	f := signOffFixture()
	var out bytes.Buffer

	rep, err := migrateSignOffs(context.Background(), f, "person:ann", &out)

	require.NoError(t, err)
	assert.Equal(t, signOffReport{Migrated: 5, Changed: 1, Skipped: 1}, rep)
	assert.Equal(t, []string{
		"person:ann note t1 -- Sign-off asked: Is the intro right? | Link: https://a.example/intro",
		"person:ann label add t1 utena:approver:person:ann,utena:done",
		"person:ann close g1 --reason=migrated to an approval of t1",
		"person:ann note t2 -- Sign-off asked: First question",
		"person:ann label add t2 utena:approver:person:ann,utena:done",
		"person:ann close g2 --reason=migrated to an approval of t2",
		"person:ann note t2 -- Sign-off asked: Second question",
		"person:ann close g3 --reason=migrated to an approval of t2",
		"person:ann note t3 -- Sign-off asked: Ship it?",
		"person:ann label remove t3 utena:approver:person:bob",
		"person:ann label add t3 utena:approver:person:ann,utena:done",
		"person:ann close g4 --reason=migrated to an approval of t3",
		"person:ann note t4 -- Sign-off asked: Unassigned?",
		"person:ann label add t4 utena:approver:person:ann,utena:done",
		"person:ann close g5 --reason=migrated to an approval of t4",
		"person:ann close g6 --reason=migrated: no open task waited on it",
	}, f.calls)
	assert.Contains(t, out.String(), "changed approver person:bob to person:ann on t3\n")
	assert.Contains(t, out.String(), "g6: closed, no open task waited on it\n")
	assert.Equal(t, "open", f.find("g8").Status, "a plain wait is left alone")
	assert.Equal(t, "closed", f.find("g7").Status)
}

func TestMigrateSignOffs_ATaskKeepsItsStatusAndHolderAndIsMarkedForTheApprover(t *testing.T) {
	t.Parallel()
	f := signOffFixture()
	f.find("t1").Assignee = "ws.impl"

	_, err := migrateSignOffs(context.Background(), f, "person:ann", &bytes.Buffer{})

	require.NoError(t, err)
	t1 := *f.find("t1")
	approver, legacy := t1.Approver()
	assert.Equal(t, "person:ann", approver)
	assert.False(t, legacy)
	assert.True(t, t1.Marked())
	assert.Equal(t, "in_progress", t1.Status)
	assert.Equal(t, "ws.impl", t1.Assignee)
	t4 := *f.find("t4")
	assert.True(t, t4.Marked(), "an open unassigned task is marked too")
	assert.Equal(t, "it is awaiting approval", t4.NotReady(), "so it stays out of the ready lists")
	assert.Equal(t, 2, strings.Count(f.find("t2").Notes, "Sign-off asked:"), "two gates on one task give two notes")
	assert.Equal(t, 1, strings.Count(strings.Join(f.find("t2").Labels, ","), "utena:done"), "and one marker")
}

func TestMigrateSignOffs_ARerunHasNothingLeftToDo(t *testing.T) {
	t.Parallel()
	f := signOffFixture()
	_, err := migrateSignOffs(context.Background(), f, "person:ann", &bytes.Buffer{})
	require.NoError(t, err)
	done := len(f.calls)

	var out bytes.Buffer
	rep, err := migrateSignOffs(context.Background(), f, "person:ann", &out)

	require.NoError(t, err)
	assert.Equal(t, signOffReport{}, rep)
	assert.Len(t, f.calls, done, "no write")
	assert.Empty(t, out.String())
}

func TestMigrateSignOffs_ARunThatStopsHalfWayRunsAgainCleanAndRepeatsNothing(t *testing.T) {
	t.Parallel()
	f := signOffFixture()
	f.failing = map[string]bool{"g1": true}
	var out bytes.Buffer

	rep, err := migrateSignOffs(context.Background(), f, "person:ann", &out)

	require.NoError(t, err)
	assert.Equal(t, 1, rep.Failed)
	assert.Equal(t, 4, rep.Migrated, "the other gates are done")
	assert.Contains(t, out.String(), "g1: failed to close: bd said no")
	assert.Equal(t, "open", f.find("g1").Status)
	before := len(f.calls)

	f.failing = nil
	rep, err = migrateSignOffs(context.Background(), f, "person:ann", &out)

	require.NoError(t, err)
	assert.Equal(t, signOffReport{Migrated: 1}, rep)
	assert.Equal(t, []string{"person:ann close g1 --reason=migrated to an approval of t1"}, f.calls[before:], "the note and the labels are not repeated")
}

func TestMigrateSignOffs_AGateThatBlocksAGoalIsReportedAndLeftOpen(t *testing.T) {
	t.Parallel()
	f := &fakeStore{items: []work.Item{
		gateItem("g1", "Ship the goal?", "", "sign-off"),
		{ID: "e1", Title: "Goal", Type: "epic", Status: "open", Dependencies: []work.Dependency{{ID: "g1", Type: "blocks"}}},
	}}
	var out bytes.Buffer

	rep, err := migrateSignOffs(context.Background(), f, "person:ann", &out)

	require.NoError(t, err)
	assert.Equal(t, signOffReport{Failed: 1}, rep)
	assert.Empty(t, f.calls, "nothing is written or closed")
	assert.Contains(t, out.String(), "g1: skipped, it blocks the goal e1")
	assert.Equal(t, "open", f.find("g1").Status)
}

func TestOpenSignOffs_CountsOnlyOpenGatesWithTheLabel(t *testing.T) {
	t.Parallel()

	got := openSignOffs(signOffFixture().items)

	var ids []string
	for _, g := range got {
		ids = append(ids, g.ID)
	}
	assert.Equal(t, []string{"g1", "g2", "g3", "g4", "g5", "g6"}, ids)
}

func TestServerMigrateSignOffs_WithNoHandOverItExitsOneAndTouchesNothing(t *testing.T) {
	t.Parallel()
	w := newHandOverWorld(t)

	code, stdout, stderr := runWithEnv(t, w.env, "server", "migrate-signoffs")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: server migrate-signoffs: run server hand-over first\n", stderr)
	assert.False(t, w.side.saw("POST /issues:batchApply"))
}

func TestServerMigrateSignOffs_AfterTheHandOverWithNoGatesItReportsZeroAndBdDownIsExitFour(t *testing.T) {
	t.Parallel()
	w := newHandOverWorld(t)
	code, _, stderr := w.run("ann")
	require.Equal(t, 0, code, stderr)

	code, stdout, stderr := runWithEnv(t, w.env, "server", "migrate-signoffs")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "migrated 0, changed approver 0, skipped 0\n", stdout)

	w.side.issuesStatus.Store(500)
	code, stdout, stderr = runWithEnv(t, w.env, "server", "migrate-signoffs")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "utena: server migrate-signoffs:")
}

func TestWarnOpenSignOffs_SaysHowManyRemain(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := newTestLogger(&buf)

	warnOpenSignOffs(context.Background(), logger, signOffFixture())

	assert.Contains(t, buf.String(), fmt.Sprintf("%d open sign-off gates remain: run utena server migrate-signoffs", 6))
	buf.Reset()
	warnOpenSignOffs(context.Background(), logger, &fakeStore{})
	assert.Empty(t, buf.String())
}
