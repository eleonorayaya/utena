package artifacts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/tui/store/artifacts"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

func fake() *tuitest.FakeArtifacts {
	return tuitest.NewFakeArtifacts(map[string][]tuitest.Version{"t1": {{Name: "plan.md", Body: "# One"}, {Name: "plan.md", Body: "# Two"}, {Name: "log.txt", Body: "hi"}}})
}

func TestListLoadsTheLatestVersionOfEachArtifactInOneCall(t *testing.T) {
	f := fake()
	s, cmd := artifacts.New(f).List("t1")
	assert.True(t, s.Artifacts("t1").Loading)
	s, _ = s.Update(cmd())
	e := s.Artifacts("t1")
	assert.False(t, e.Loading)
	require.Len(t, e.Data, 2)
	assert.Equal(t, 2, e.Data[0].Version)
	assert.Equal(t, []string{"list t1"}, f.Calls())
}

func TestVersionsAreOldestFirst(t *testing.T) {
	s, cmd := artifacts.New(fake()).Versions("t1", "plan.md")
	s, _ = s.Update(cmd())
	v := s.VersionsOf("t1", "plan.md").Data
	require.Len(t, v, 2)
	assert.Equal(t, 1, v[0].Version)
}

func TestAVersionIsReadOnce(t *testing.T) {
	f := fake()
	s, cmd := artifacts.New(f).Read("t1", "plan.md", 1)
	assert.True(t, s.Body("t1", "plan.md", 1).Loading)
	s, _ = s.Update(cmd())
	assert.Equal(t, "# One", string(s.Body("t1", "plan.md", 1).Data))
	_, cmd = s.Read("t1", "plan.md", 1)
	assert.Nil(t, cmd)
	assert.Equal(t, []string{"read t1 plan.md 1"}, f.Calls())
}

func TestAFailedReadIsKeptAndReadAgain(t *testing.T) {
	s, cmd := artifacts.New(fake()).Read("t1", "plan.md", 9)
	s, _ = s.Update(cmd())
	assert.Error(t, s.Body("t1", "plan.md", 9).Err)
	_, cmd = s.Read("t1", "plan.md", 9)
	assert.NotNil(t, cmd)
}
