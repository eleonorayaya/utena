package config

import (
	"encoding/json"
	"testing"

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
