package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

const loginA = "3f2504e0-4f89-41d3-9a0c-0305e82c3301"

type renameWorld struct {
	t   *testing.T
	env environment
	db  *database.DB
}

func newRenameWorld(t *testing.T) *renameWorld {
	t.Helper()
	url := testsupport.NewDatabaseURL(t)
	setting := testsupport.SettingFor(t, url)
	env, _ := envWithSidecar(t, map[string]string{setting.Env: setting.Value})
	db := testsupport.OpenURL(t, url, testsupport.Settings{})
	require.NoError(t, db.Migrate(context.Background(), testsupport.Logger()))
	return &renameWorld{t: t, env: env, db: db}
}

func (w *renameWorld) run(args ...string) (int, string, string) {
	w.t.Helper()
	return runWithEnv(w.t, w.env, append([]string{"server", "rename-person"}, args...)...)
}

func (w *renameWorld) names() []string {
	w.t.Helper()
	var out []string
	require.NoError(w.t, w.db.Gorm().Model(&model.Person{}).Where("subject = ?", loginA).Pluck("name", &out).Error)
	return out
}

func TestServerRenamePerson_NamesALoginRenamesItAndIsIdempotent(t *testing.T) {
	t.Parallel()
	w := newRenameWorld(t)

	code, stdout, stderr := w.run(loginA, "ann")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, loginA+" named as ann\n", stdout)
	assert.Equal(t, []string{"ann"}, w.names())

	code, stdout, _ = w.run(loginA, "ann")
	assert.Equal(t, 0, code)
	assert.Equal(t, loginA+" is already ann\n", stdout)

	code, stdout, _ = w.run(loginA, "anna")
	assert.Equal(t, 0, code)
	assert.Equal(t, loginA+" renamed as anna\n", stdout)
	assert.Equal(t, []string{"anna"}, w.names())
}

func TestServerRenamePerson_DryRunWritesNothing(t *testing.T) {
	t.Parallel()
	w := newRenameWorld(t)

	code, stdout, stderr := w.run("--dry-run", loginA, "ann")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "would be: "+loginA+" named as ann\n", stdout)
	assert.Empty(t, w.names())
}

func TestServerRenamePerson_ANameAnotherLoginHoldsExitsOneAndABadUUIDExitsTwo(t *testing.T) {
	t.Parallel()
	w := newRenameWorld(t)
	require.NoError(t, w.db.Gorm().Create(&model.Person{Name: "bob", Subject: "other-sub"}).Error)

	code, _, stderr := w.run(loginA, "bob")
	assert.Equal(t, 1, code)
	assert.Equal(t, "utena: server rename-person: bob is held by another login\n", stderr)
	assert.Empty(t, w.names())

	code, _, _ = w.run("not-a-uuid", "ann")
	assert.Equal(t, 2, code)
}
