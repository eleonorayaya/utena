package config

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWork_Validate(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		w    Work
		want string
	}{
		"all good":        {w: Work{Dir: "/a", SharedDir: "/b", Port: 4000}},
		"nothing set":     {w: Work{}},
		"only a dir":      {w: Work{Dir: "/a"}},
		"relative dir":    {w: Work{Dir: "a/b"}, want: "work.dir"},
		"relative shared": {w: Work{SharedDir: "b"}, want: "work.shared_dir"},
		"port 65536":      {w: Work{Port: 65536}, want: "work.port"},
		"negative port":   {w: Work{Port: -1}, want: "work.port"},
		"port 65535":      {w: Work{Port: 65535}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := tc.w.Validate()
			if tc.want == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestWork_MissingReportsPortZeroAndEmptyPaths(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"work.dir", "work.shared_dir", "work.port"}, Work{}.Missing())
	assert.Equal(t, []string{"work.port"}, Work{Dir: "/a", SharedDir: "/b"}.Missing())
	assert.Empty(t, Work{Dir: "/a", SharedDir: "/b", Port: 1}.Missing())
}

func TestValidatePort(t *testing.T) {
	t.Parallel()
	for _, bad := range []int{0, -1, 65536} {
		assert.Error(t, ValidatePort(bad), bad)
	}
	for _, ok := range []int{1, 3309, 65535} {
		assert.NoError(t, ValidatePort(ok), ok)
	}
}

func TestConfig_WorkSectionRoundTripsAndIsOmittedWhenEmpty(t *testing.T) {
	t.Parallel()
	data, err := json.Marshal(Config{Work: Work{Dir: "/a", SharedDir: "/b", Port: 7}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"work":{"dir":"/a","shared_dir":"/b","port":7}}`, string(data))
	data, err = json.Marshal(Config{})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(data))
}

func TestWork_Timeout(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 30*time.Second, Work{}.TimeoutValue())
	assert.Equal(t, 2*time.Minute, Work{Timeout: "2m"}.TimeoutValue())
	assert.NoError(t, Work{Timeout: "1ms"}.Validate())
	assert.Empty(t, Work{Dir: "/a", SharedDir: "/b", Port: 1}.Missing(), "the timeout is not a required value")
	for _, bad := range []string{"0", "0s", "-5s", "soon", "10"} {
		err := Work{Timeout: bad}.Validate()
		require.Error(t, err, bad)
		assert.Contains(t, err.Error(), "work.timeout")
	}
}
