package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func TestServer_ABadSqliteURLExitsTwoNamingTheSetting(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"sqlite:record.db", "sqlite://host/record.db", "sqlite:///tmp/record.db?mode=ro", "sqlite::memory:", "sqlite:///:memory:", "sqlite:///tmp/x.db?mode=memory"} {
		code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
			"UTENA_DATABASE_URL": value,
			"UTENA_TOKEN":        testsupport.Token,
		}), "server")

		assert.Equal(t, 2, code, value)
		assert.Contains(t, stderr, "server.database_url", value)
	}
}

func TestServer_MaxConnectionsBelowTwoExitsTwoNamingTheSetting(t *testing.T) {
	t.Parallel()

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
		"UTENA_DATABASE_URL": "sqlite:",
		"UTENA_TOKEN":        testsupport.Token,
	}), "server", "--database-max-connections", "1")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "server.database_max_connections")
}

func TestServer_AJSONNumberForTheCapExitsOne(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "c.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"server":{"database_url":"sqlite:","database_max_connections":4}}`), 0o600))

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path, "UTENA_TOKEN": testsupport.Token}), "server")

	assert.Equal(t, 1, code, stderr)
}

func TestOpenDatabase_BareSqliteIsRecordDBUnderHomeAndTheDirectoryIsPrivate(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	env := envWith(t, map[string]string{"HOME": home})
	var s config.Server
	s.Defaults()
	s.DatabaseURL = "sqlite:"

	db, err := openDatabase(env, s, testsupport.Logger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	assert.FileExists(t, filepath.Join(home, "utena", "record.db"))
	info, err := os.Stat(filepath.Join(home, "utena"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

func TestOpenDatabase_BareSqliteWithoutAHomeIsAnError(t *testing.T) {
	t.Parallel()
	var s config.Server
	s.Defaults()
	s.DatabaseURL = "sqlite:"

	_, err := openDatabase(envWith(t, nil), s, testsupport.Logger())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "HOME")
}
