package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
)

func artifactsFromEnv(env map[string]string) (config.Artifacts, error) {
	var a config.Artifacts
	a.Defaults()
	a.ApplyEnv(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	return a, a.Validate()
}

func s3Env(extra map[string]string) map[string]string {
	env := map[string]string{
		"UTENA_ARTIFACTS_STORE":            "s3",
		"UTENA_ARTIFACTS_S3_ENDPOINT":      "https://store.example",
		"UTENA_ARTIFACTS_S3_BUCKET":        "b",
		config.EnvArtifactsAccessKeyID:     "id",
		config.EnvArtifactsSecretAccessKey: "secret",
	}
	for k, v := range extra {
		if v == "" {
			delete(env, k)
			continue
		}
		env[k] = v
	}
	return env
}

func TestArtifacts_DefaultsAreTheDirStore(t *testing.T) {
	t.Parallel()
	a, err := artifactsFromEnv(nil)
	require.NoError(t, err)
	assert.Equal(t, config.ArtifactsDir, a.Store)
	assert.Equal(t, int64(104857600), a.MaxSizeValue())
	assert.True(t, a.NeedsHome())
	assert.Equal(t, "/h/utena/artifacts", a.Resolve("/h").Dir)
}

func TestArtifacts_AnS3StoreWithEverythingSetIsValidAndAnImageDirIsUnused(t *testing.T) {
	t.Parallel()
	a, err := artifactsFromEnv(s3Env(map[string]string{"UTENA_ARTIFACTS_DIR": "/srv/utena/artifacts"}))
	require.NoError(t, err)
	assert.False(t, a.NeedsHome())
	assert.True(t, a.PathStyleValue())
}

func TestArtifacts_Validate(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		env  map[string]string
		want string
	}{
		"unknown store":         {map[string]string{"UTENA_ARTIFACTS_STORE": "ftp"}, "artifacts.store must be dir or s3"},
		"relative dir":          {map[string]string{"UTENA_ARTIFACTS_DIR": "rel"}, "artifacts.dir must be an absolute path"},
		"s3 key with dir":       {map[string]string{"UTENA_ARTIFACTS_S3_BUCKET": "b"}, "artifacts.s3_bucket is set but artifacts.store is dir"},
		"secret with dir":       {map[string]string{config.EnvArtifactsSecretAccessKey: "x"}, config.EnvArtifactsSecretAccessKey + " is set but artifacts.store is dir"},
		"zero size":             {map[string]string{"UTENA_ARTIFACTS_MAX_SIZE": "0"}, "artifacts.max_size must be an integer of at least 1"},
		"bad timeout":           {map[string]string{"UTENA_ARTIFACTS_TIMEOUT": "soon"}, "artifacts.timeout must be a positive duration"},
		"s3 without bucket":     {s3Env(map[string]string{"UTENA_ARTIFACTS_S3_BUCKET": ""}), "artifacts.s3_bucket is required"},
		"s3 endpoint with path": {s3Env(map[string]string{"UTENA_ARTIFACTS_S3_ENDPOINT": "https://x/y"}), "artifacts.s3_endpoint must be an http or https URL"},
		"s3 without secret":     {s3Env(map[string]string{config.EnvArtifactsSecretAccessKey: ""}), config.EnvArtifactsSecretAccessKey + " is required"},
		"s3 bad prefix":         {s3Env(map[string]string{"UTENA_ARTIFACTS_S3_PREFIX": "Up"}), "artifacts.s3_prefix must match"},
		"s3 bad path style":     {s3Env(map[string]string{"UTENA_ARTIFACTS_S3_PATH_STYLE": "yes"}), "artifacts.s3_path_style must be true or false"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := artifactsFromEnv(tc.env)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}
