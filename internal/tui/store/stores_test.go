package store_test

import (
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store"
	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/store/work"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

var down = &net.OpError{Op: "dial", Err: errors.New("refused")}

func build(w *tuitest.FakeWork, a *tuitest.FakeArtifacts) store.Stores {
	ws, as := work.New(w), artifacts.New(a)
	return store.Stores{Work: &ws, Artifacts: &as}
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
