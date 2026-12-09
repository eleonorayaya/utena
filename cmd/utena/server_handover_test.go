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

type handOverWorld struct {
	t    *testing.T
	env  environment
	side *sidecar
	db   *database.DB
}

func newHandOverWorld(t *testing.T) *handOverWorld {
	t.Helper()
	url := testsupport.NewDatabaseURL(t)
	setting := testsupport.SettingFor(t, url)
	env, side := envWithSidecar(t, map[string]string{setting.Env: setting.Value})
	db := testsupport.OpenURL(t, url, testsupport.Settings{})
	require.NoError(t, db.Migrate(context.Background(), testsupport.Logger()))
	host := model.Host{Name: "box", Endpoint: "unix:///s"}
	require.NoError(t, db.Gorm().Create(&host).Error)
	require.NoError(t, db.Gorm().Create(&model.Project{Name: "alpha", HostID: host.ID}).Error)
	return &handOverWorld{t: t, env: env, side: side, db: db}
}

func (w *handOverWorld) run(args ...string) (int, string, string) {
	w.t.Helper()
	return runWithEnv(w.t, w.env, append([]string{"server", "hand-over"}, args...)...)
}

func (w *handOverWorld) grants() int64 {
	w.t.Helper()
	var n int64
	require.NoError(w.t, w.db.Gorm().Model(&model.Grant{}).Count(&n).Error)
	return n
}

func TestServerHandOver_GivesTodaysThingsToThePersonOnceAndSaysHowMany(t *testing.T) {
	t.Parallel()
	w := newHandOverWorld(t)
	body := `{"items":[{"id":"ut-1.1","status":"in_progress","assignee":"owner"}]}`
	w.side.issues.Store(&body)

	code, stdout, stderr := w.run("ann")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "handed over to person:ann: 15 added, 0 already present\n", stdout)
	assert.Equal(t, int64(15), w.grants())
	var held []string
	require.NoError(t, w.db.Gorm().Model(&model.Grant{}).Where("resource = ? AND scope = ?", "work", "ut-1.1").Pluck("principal", &held).Error)
	assert.Equal(t, []string{"person:ann"}, held, "the stored owner is read as the person")

	code, stdout, stderr = w.run("person:ann")
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "handed over to person:ann: 0 added, 15 already present\n", stdout)
}

func TestServerHandOver_ASecondPersonExitsOneAndWritesNothing(t *testing.T) {
	t.Parallel()
	w := newHandOverWorld(t)
	code, _, stderr := w.run("ann")
	require.Equal(t, 0, code, stderr)
	before := w.grants()

	code, stdout, stderr := w.run("bob")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Equal(t, "utena: server hand-over: already handed over to person:ann\n", stderr)
	assert.Equal(t, before, w.grants())
}

func TestServerHandOver_ABadPersonOrNoPersonExitsTwoBeforeAnyWork(t *testing.T) {
	t.Parallel()
	w := newHandOverWorld(t)
	for _, args := range [][]string{{}, {"a", "b"}, {"-x"}, {"a b"}, {"person:"}, {"person:person:ann"}} {
		code, stdout, stderr := w.run(args...)
		assert.Equal(t, 2, code, "%q: %s", args, stderr)
		assert.Empty(t, stdout, args)
		assert.NotEmpty(t, stderr, args)
	}
	assert.Zero(t, w.grants())
}

func TestServerHandOver_AWorkStoreThatAnswersWithAnErrorExitsFour(t *testing.T) {
	t.Parallel()
	w := newHandOverWorld(t)
	w.side.issuesStatus.Store(500)

	code, stdout, stderr := w.run("ann")

	assert.Equal(t, 4, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "utena: server hand-over: ")
	assert.Zero(t, w.grants())
}

func TestServerHandOver_TwoProjectsWithOneNameExitOneNamingThem(t *testing.T) {
	t.Parallel()
	w := newHandOverWorld(t)
	other := model.Host{Name: "box2", Endpoint: "unix:///t"}
	require.NoError(t, w.db.Gorm().Create(&other).Error)
	require.NoError(t, w.db.Gorm().Create(&model.Project{Name: "alpha", HostID: other.ID}).Error)

	code, _, stderr := w.run("ann")

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "utena: server hand-over: project alpha exists on more than one host")
	assert.Zero(t, w.grants())
}

func TestServerHandOver_IsListedUnderServerHelpButNotInTheGuide(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runWithEnv(t, envWith(t, nil), "server", "--help")

	require.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "hand-over")
	code, guide, stderr := runWithEnv(t, envWith(t, nil), "skill", "show")
	require.Equal(t, 0, code, stderr)
	assert.NotContains(t, guide, "hand-over")
}
