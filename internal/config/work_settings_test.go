package config

import (
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWork_DefaultsGiveAValidSectionWithTheLoopbackHostAndDefaultPort(t *testing.T) {
	t.Parallel()
	var w Work
	w.Defaults()

	assert.Equal(t, DefaultWorkHost, w.Host)
	assert.Equal(t, DefaultWorkPort, w.Port)
	assert.NoError(t, w.Validate())
	assert.Equal(t, "127.0.0.1", w.Resolve("/home/u").Host)
	assert.Equal(t, 31411, w.Resolve("/home/u").Port)
}

func TestWork_ApplyEnvOverridesTheFileValuesAndFlagsOverrideTheEnvironment(t *testing.T) {
	t.Parallel()
	env := map[string]string{
		"UTENA_WORK_DIR": "/env/dir", "UTENA_WORK_SHARED_DIR": "/env/shared", "UTENA_WORK_PORT": "4000",
		"UTENA_WORK_HOST": "dolt", "UTENA_WORK_TIMEOUT": "7s", "UTENA_WORK_INIT_TIMEOUT": "9s",
	}
	w := Work{Dir: "/file/dir", Port: 1}
	w.ApplyEnv(func(k string) (string, bool) { v, ok := env[k]; return v, ok })

	assert.Equal(t, Work{Dir: "/env/dir", SharedDir: "/env/shared", Port: 4000, Host: "dolt", Timeout: "7s", InitTimeout: "9s"}, w)

	fs := pflag.NewFlagSet("t", pflag.ContinueOnError)
	w.RegisterFlags(fs)
	require.NoError(t, fs.Parse([]string{"--work-host", "other", "--work-port", "5000"}))
	w.ApplyFlags(fs)
	assert.Equal(t, "other", w.Host)
	assert.Equal(t, 5000, w.Port)
	assert.Equal(t, "/env/dir", w.Dir)
}

func TestWork_ABadPortInTheEnvironmentOrAHostWithSpacesFailsValidate(t *testing.T) {
	t.Parallel()
	var w Work
	w.ApplyEnv(func(k string) (string, bool) { return "abc", k == "UTENA_WORK_PORT" })
	err := w.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "work.port")

	for _, host := range []string{"a b", "-x", "a/b", "u@h"} {
		err := Work{Host: host}.Validate()
		require.Error(t, err, host)
		assert.Contains(t, err.Error(), "work.host")
	}
	assert.NoError(t, Work{Host: "dolt.internal"}.Validate())
	assert.NoError(t, Work{Host: "::1"}.Validate())
}
