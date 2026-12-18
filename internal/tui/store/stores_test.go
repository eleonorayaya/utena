package store_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/agents"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/projects"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var down = tuitest.ClosedPortError()

func build(w *tuitest.FakeWork, a *tuitest.FakeArtifacts) store.Stores {
	ws, as, ps, gs := work.New(w), artifacts.New(a), projects.New(tuitest.NewFakeProjects("ut")), agents.New(tuitest.NewFakeAgents())
	return store.Stores{Work: &ws, Artifacts: &as, Projects: &ps, Agents: &gs}
}

func TestStoresReportTheFirstErrorOfflineAndTheLatestGoodRead(t *testing.T) {
	st := build(tuitest.NewFakeWork(tuitest.Approvals(1)), tuitest.NewFakeArtifacts(nil))
	assert.NoError(t, st.Err())
	assert.False(t, st.Offline())
	assert.True(t, st.Updated().IsZero())

	*st.Work, _ = st.Work.Update(work.Listed{List: tuitest.Approvals(1)})
	at := st.Updated()
	assert.False(t, at.IsZero())

	*st.Artifacts, _ = st.Artifacts.Update(artifacts.Listed{Item: "t1", Err: errors.New("500")})
	assert.EqualError(t, st.Err(), "500")
	assert.False(t, st.Offline())

	*st.Work, _ = st.Work.Update(work.Listed{Err: down})
	assert.EqualError(t, st.Err(), down.Error(), "the first store's error comes first")
	assert.True(t, st.Offline(), "offline when any read could not reach the server")
	assert.Equal(t, at, st.Updated())
}

func TestRetryReadsAgainOnlyInTheStoresThatFailed(t *testing.T) {
	w := tuitest.NewFakeWork(tuitest.Approvals(1))
	a := tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "plan.md", Body: "x"}}})
	st := build(w, a)
	*st.Work, _ = st.Work.Update(work.Listed{List: tuitest.Approvals(1)})
	*st.Artifacts, _ = st.Artifacts.Update(artifacts.Listed{Item: "t1", Err: errors.New("500")})

	cmd := st.Retry()
	require.NotNil(t, cmd)
	msg := cmd()
	assert.Empty(t, w.Calls(), "the work store did not fail and is not read again")
	assert.Equal(t, []string{"list t1"}, a.Calls())
	require.IsType(t, artifacts.Listed{}, msg)
	*st.Artifacts, _ = st.Artifacts.Update(msg)
	assert.NoError(t, st.Err())
}

func TestAFailedProjectsReadIsReportedAndRetriedAlone(t *testing.T) {
	w := tuitest.NewFakeWork(tuitest.Approvals(1))
	st := build(w, tuitest.NewFakeArtifacts(nil))
	*st.Work, _ = st.Work.Update(work.Listed{List: tuitest.Approvals(1)})
	*st.Projects, _ = st.Projects.Update(projects.Listed{Err: down})
	assert.Error(t, st.Err())
	assert.True(t, st.Offline())

	cmd := st.Retry()
	require.NotNil(t, cmd)
	msg := cmd()
	require.IsType(t, projects.Listed{}, msg)
	assert.Empty(t, w.Calls())
	*st.Projects, _ = st.Projects.Update(msg)
	assert.NoError(t, st.Err())
}

func TestAFailedAgentsReadIsReportedAndRetriedAlone(t *testing.T) {
	w := tuitest.NewFakeWork(tuitest.Approvals(1))
	fake := tuitest.NewFakeAgents()
	st := build(w, tuitest.NewFakeArtifacts(nil))
	*st.Agents = agents.New(fake)
	*st.Agents, _ = st.Agents.Update(agents.Listed{Err: down})
	assert.Error(t, st.Err())
	assert.True(t, st.Offline())

	cmd := st.Retry()
	require.NotNil(t, cmd)
	msg := cmd()
	require.IsType(t, agents.Listed{}, msg)
	assert.Empty(t, w.Calls())
	assert.Equal(t, 1, fake.Calls())
	*st.Agents, _ = st.Agents.Update(msg)
	assert.NoError(t, st.Err())
}
