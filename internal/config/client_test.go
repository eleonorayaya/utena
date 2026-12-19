package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

func TestClient_DefaultsEnvAndValidate(t *testing.T) {
	t.Parallel()
	var c config.Client
	c.Defaults()
	require.NoError(t, c.Validate())
	assert.Equal(t, "10s", c.Timeout)
	assert.Equal(t, "5s", c.ProbeTimeout)

	env := map[string]string{"UTENA_TIMEOUT": "3s", "UTENA_PROBE_TIMEOUT": "750ms"}
	c.ApplyEnv(func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	})

	require.NoError(t, c.Validate())
	assert.Equal(t, "3s", c.Timeout)
	assert.Equal(t, "750ms", c.ProbeTimeout)
}

func TestClient_ValidateNamesTheBadSetting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		timeout      string
		probe        string
		wantKey, env string
	}{
		{"bad timeout", "soon", "5s", "client.timeout", "UTENA_TIMEOUT"},
		{"zero timeout", "0s", "5s", "client.timeout", "UTENA_TIMEOUT"},
		{"negative probe", "10s", "-1s", "client.probe_timeout", "UTENA_PROBE_TIMEOUT"},
		{"empty probe", "10s", "", "client.probe_timeout", "UTENA_PROBE_TIMEOUT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := config.Client{Timeout: tt.timeout, ProbeTimeout: tt.probe}

			err := c.Validate()

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantKey)
			assert.Contains(t, err.Error(), tt.env)
			assert.NotContains(t, err.Error(), "flag")
		})
	}
}
