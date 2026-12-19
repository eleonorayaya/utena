package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWork_ResolveFillsEveryEmptyFieldAndKeepsEachSetField(t *testing.T) {
	t.Parallel()
	for mask := 0; mask < 8; mask++ {
		var w Work
		want := Work{Dir: "/home/u/utena/work", SharedDir: "/home/u/utena/work-server", Host: DefaultWorkHost, Port: DefaultWorkPort}
		if mask&1 != 0 {
			w.Dir, want.Dir = "/set/dir", "/set/dir"
		}
		if mask&2 != 0 {
			w.SharedDir, want.SharedDir = "/set/shared", "/set/shared"
		}
		if mask&4 != 0 {
			w.Port, want.Port = 40000, 40000
		}

		assert.Equal(t, want, w.Resolve("/home/u"), mask)
	}
}

func TestWork_ResolveLeavesTheTimeoutsAloneAndGivesAValidSection(t *testing.T) {
	t.Parallel()
	w := Work{Timeout: "5s", InitTimeout: "9s"}.Resolve("/home/u")

	assert.Equal(t, "5s", w.Timeout)
	assert.Equal(t, "9s", w.InitTimeout)
	assert.NoError(t, Work{}.Resolve("/home/u").Validate())
	assert.Empty(t, Work{}.Resolve("/home/u").Missing())
}

func TestWork_NeedsHomeOnlyForAMissingDirectory(t *testing.T) {
	t.Parallel()
	assert.True(t, Work{}.NeedsHome())
	assert.True(t, Work{Dir: "/a"}.NeedsHome())
	assert.True(t, Work{SharedDir: "/a"}.NeedsHome())
	assert.False(t, Work{Dir: "/a", SharedDir: "/b"}.NeedsHome())
}

func TestDefaultWorkPort_IsNotTheUsualBdPortsAndIsBelowTheEphemeralRanges(t *testing.T) {
	t.Parallel()
	assert.NotEqual(t, 3308, DefaultWorkPort)
	assert.NotEqual(t, 3307, DefaultWorkPort)
	assert.NoError(t, ValidatePort(DefaultWorkPort))
	assert.Less(t, DefaultWorkPort, 32768)
}

func TestWork_InitTimeout(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 2*time.Minute, Work{}.InitTimeoutValue())
	assert.Equal(t, 90*time.Second, Work{InitTimeout: "90s"}.InitTimeoutValue())
	for _, bad := range []string{"0s", "-1m", "soon", "5"} {
		err := Work{InitTimeout: bad}.Validate()
		require.Error(t, err, bad)
		assert.Contains(t, err.Error(), "work.init_timeout")
	}
	assert.NoError(t, Work{InitTimeout: "1s"}.Validate())
	assert.Empty(t, Work{Dir: "/a", SharedDir: "/b", Port: 1}.Missing())
	assert.Equal(t, []string{"work.dir", "work.shared_dir", "work.port"}, Work{InitTimeout: "1s"}.Missing())
}
