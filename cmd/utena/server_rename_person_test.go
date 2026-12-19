package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

const loginA = "3f2504e0-4f89-41d3-9a0c-0305e82c3301"

type renameWorld struct {
	t    *testing.T
	env  environment
	side *sidecar
	db   *database.DB
}

func newRenameWorld(t *testing.T) *renameWorld {
	t.Helper()
	url := testsupport.NewDatabaseURL(t)
	setting := testsupport.SettingFor(t, url)
	env, side := envWithSidecar(t, map[string]string{setting.Env: setting.Value})
	db := testsupport.OpenURL(t, url, testsupport.Settings{})
	require.NoError(t, db.Migrate(context.Background(), testsupport.Logger()))
	return &renameWorld{t: t, env: env, side: side, db: db}
}

func (w *renameWorld) run(args ...string) (int, string, string) {
	w.t.Helper()
	return runWithEnv(w.t, w.env, append([]string{"server", "rename-person"}, args...)...)
}

func (w *renameWorld) know(name string) {
	w.t.Helper()
	require.NoError(w.t, w.db.Gorm().Create(&model.Person{Name: name, FirstSeen: time.Now(), LastSeen: time.Now()}).Error)
}

func (w *renameWorld) artifact(by string) {
	w.t.Helper()
	a := model.Artifact{ID: model.NewID(), Item: "ut-1.2", Name: "plan-" + by, LastVersion: 1}
	require.NoError(w.t, w.db.Gorm().Create(&a).Error)
	require.NoError(w.t, w.db.Gorm().Create(&model.ArtifactVersion{ArtifactID: a.ID, Version: 1, ObjectKey: "k-" + by, SHA256: "s-" + by, CreatedBy: by}).Error)
}

func (w *renameWorld) artifactAuthors() []string {
	w.t.Helper()
	var out []string
	require.NoError(w.t, w.db.Gorm().Model(&model.ArtifactVersion{}).Pluck("created_by", &out).Error)
	return out
}

// writes are the bodies of the requests that changed an item.
func (w *renameWorld) writes() []string {
	var out []string
	for _, r := range w.side.fake.Requests() {
		if r.Method == http.MethodPatch || r.Method == http.MethodPost {
			out = append(out, r.Method+" "+r.Path+" "+r.Body)
		}
	}
	return out
}

func (w *renameWorld) items(body string) { w.side.issues.Store(&body) }

const storedItems = `{"items":[
{"id":"ut-1.2","status":"in_progress","assignee":"person:` + loginA + `","labels":["project:alpha","utena:approver:person:` + loginA + `"]},
{"id":"ut-1.3","status":"open","labels":["utena:approver:person:` + loginA + `"]},
{"id":"ut-1.4","status":"in_progress","assignee":"person:bob"}]}`

func TestServerRenamePerson_MovesWhatIsStoredUnderTheLoginAndCountsIt(t *testing.T) {
	t.Parallel()
	w := newRenameWorld(t)
	w.know("ann")
	w.items(storedItems)
	w.artifact("person:" + loginA)
	w.artifact("person:bob")

	code, stdout, stderr := w.run(loginA, "ann")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "renamed 2 items, 1 artifacts\n", stdout)
	assert.ElementsMatch(t, []string{"person:ann", "person:bob"}, w.artifactAuthors())
	joined := strings.Join(w.writes(), "\n")
	assert.Contains(t, joined, "/ut-1.2")
	assert.Contains(t, joined, "person:ann")
	assert.Contains(t, joined, "utena:approver:person:ann")
	assert.NotContains(t, joined, "ut-1.4", "an item of someone else is left alone")
	var subject string
	require.NoError(t, w.db.Gorm().Model(&model.Person{}).Where("name = ?", "ann").Pluck("subject", &subject).Error)
	assert.Equal(t, loginA, subject)
}

func TestServerRenamePerson_ARerunFindsNothingMoreAndStillExitsZero(t *testing.T) {
	t.Parallel()
	w := newRenameWorld(t)
	w.know("ann")
	w.artifact("person:" + loginA)
	require.Equal(t, 0, func() int { c, _, _ := w.run(loginA, "ann"); return c }())
	w.items(`{"items":[{"id":"ut-1.4","status":"in_progress","assignee":"person:ann"}]}`)
	before := len(w.writes())

	code, stdout, stderr := w.run(loginA, "ann")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "renamed 0 items, 0 artifacts\n", stdout)
	assert.Len(t, w.writes(), before)
}

func TestServerRenamePerson_DryRunListsTheItemsAndWritesNothing(t *testing.T) {
	t.Parallel()
	w := newRenameWorld(t)
	w.know("ann")
	w.items(storedItems)
	w.artifact("person:" + loginA)

	code, stdout, stderr := w.run("--dry-run", loginA, "ann")

	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, "ut-1.2\nut-1.3\nwould rename 2 items, 1 artifacts\n", stdout)
	assert.Empty(t, w.writes())
	assert.Equal(t, []string{"person:" + loginA}, w.artifactAuthors())
}

func TestServerRenamePerson_AnUnknownNameOrALoginStoredNowhereExitsOneAndABadUUIDExitsTwo(t *testing.T) {
	t.Parallel()
	w := newRenameWorld(t)
	w.items(storedItems)

	code, _, stderr := w.run(loginA, "ann")
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "ann is not a person this server knows")

	w.know("ann")
	w.items(`{"items":[]}`)
	code, _, stderr = w.run(loginA, "ann")
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "person:"+loginA+" is stored nowhere")
	assert.Empty(t, w.writes())

	code, _, _ = w.run("not-a-uuid", "ann")
	assert.Equal(t, 2, code)
}
