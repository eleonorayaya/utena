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

func TestServer_ARelativeSqlitePathExitsTwoNamingTheSetting(t *testing.T) {
	t.Parallel()

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
		"UTENA_TOKEN": testsupport.Token,
	}), "server", "--sqlite", "record.db")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "server.sqlite")
	assert.Contains(t, stderr, "absolute")
}

func TestServer_BothDatabasesSetExitsTwoNamingBoth(t *testing.T) {
	t.Parallel()

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
		"UTENA_SQLITE":       filepath.Join(t.TempDir(), "record.db"),
		"UTENA_DATABASE_URL": "postgres://x",
		"UTENA_TOKEN":        testsupport.Token,
	}), "server")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "server.database_url")
	assert.Contains(t, stderr, "server.sqlite")
}

func TestServer_NoDatabaseExitsTwoNamingTheDatabaseURL(t *testing.T) {
	t.Parallel()

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
		"UTENA_TOKEN": testsupport.Token,
	}), "server")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "server.database_url")
}

func TestServer_MaxConnectionsBelowTwoExitsTwoNamingTheSetting(t *testing.T) {
	t.Parallel()

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{
		"UTENA_SQLITE": filepath.Join(t.TempDir(), "record.db"),
		"UTENA_TOKEN":  testsupport.Token,
	}), "server", "--database-max-connections", "1")

	assert.Equal(t, 2, code, stderr)
	assert.Contains(t, stderr, "server.database_max_connections")
}

func TestServer_AJSONNumberForTheCapExitsOne(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "c.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"server":{"sqlite":"`+filepath.Join(dir, "record.db")+`","database_max_connections":4}}`), 0o600))

	code, _, stderr := runWithEnv(t, envWith(t, map[string]string{"UTENA_CONFIG": path, "UTENA_TOKEN": testsupport.Token}), "server")

	assert.Equal(t, 1, code, stderr)
}

func TestOpenDatabase_SqliteCreatesTheFileAndAPrivateDirectory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var s config.Server
	s.Defaults()
	s.SQLite = filepath.Join(dir, "sub", "record.db")

	db, err := openDatabase(s, testsupport.Logger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	assert.FileExists(t, s.SQLite)
	info, err := os.Stat(filepath.Join(dir, "sub"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

func TestOpenDatabase_ASqlitePathIsTakenLiterally(t *testing.T) {
	t.Parallel()
	var s config.Server
	s.Defaults()
	s.SQLite = filepath.Join(t.TempDir(), "x.db?mode=memory")

	db, err := openDatabase(s, testsupport.Logger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	assert.FileExists(t, s.SQLite)
}
