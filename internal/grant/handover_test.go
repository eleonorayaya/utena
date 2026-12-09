package grant_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
	"github.com/eleonorayaya/utena/internal/work"
)

type held []work.Item

func (h held) InProgressAll(context.Context) ([]work.Item, error) { return h, nil }

type failing struct{}

func (failing) InProgressAll(context.Context) ([]work.Item, error) {
	return nil, fmt.Errorf("bd is down")
}

type world struct {
	db    *database.DB
	store *grant.Store
	host  model.Host
	ws    model.Workspace
}

func newWorld(t *testing.T) *world {
	t.Helper()
	db := testsupport.NewMigratedDB(t)
	g := db.Gorm()
	w := &world{db: db, store: grant.NewStore(db), host: model.Host{Name: "box", Endpoint: "unix:///s"}}
	require.NoError(t, g.Create(&w.host).Error)
	require.NoError(t, g.Create(&model.Repo{Name: "r1", URL: "u"}).Error)
	require.NoError(t, g.Create(&model.Project{Name: "alpha", HostID: w.host.ID}).Error)
	require.NoError(t, g.Create(&model.Project{Name: "beta", HostID: w.host.ID}).Error)
	w.ws = model.Workspace{Name: "w1", HostID: w.host.ID}
	require.NoError(t, g.Create(&w.ws).Error)
	w.addAgent(t, "a1")
	w.addAgent(t, "a2")
	return w
}

func (w *world) addAgent(t *testing.T, name string) {
	t.Helper()
	require.NoError(t, w.db.Gorm().Create(&model.Agent{WorkspaceID: w.ws.ID, Name: name, Kind: "claude"}).Error)
}

func (w *world) rows(t *testing.T) []string {
	t.Helper()
	var list []model.Grant
	require.NoError(t, w.db.Gorm().Find(&list).Error)
	var out []string
	for _, g := range list {
		by := "-"
		if g.GrantedBy != nil {
			by = *g.GrantedBy
		}
		assert.Nil(t, g.Parent, "a hand-over grant has no parent")
		out = append(out, fmt.Sprintf("%s %s:%s:%s %s by %s", g.Principal, g.Resource, g.Scope, g.Action, g.Source, by))
	}
	slices.Sort(out)
	return out
}

var inProgress = held{
	{ID: "ut-1.1", Assignee: "w1.a1"},
	{ID: "ut-1.2", Assignee: "owner"},
	{ID: "ut-1.3", Assignee: "person:bob"},
	{ID: "ut-1.4", Assignee: ""},
}

func expected(t *testing.T) []string {
	t.Helper()
	var out []string
	person := func(resource string) {
		out = append(out, fmt.Sprintf("person:ann %s:all:create person by -", resource))
	}
	event := func(principal, resource, scope string, actions ...string) {
		for _, a := range actions {
			out = append(out, fmt.Sprintf("%s %s:%s:%s event by person:ann", principal, resource, scope, a))
		}
	}
	for _, r := range []string{"projects", "repos", "hosts", "workspaces"} {
		person(r)
	}
	event("person:ann", "hosts", "box", "manage", "delete", "use")
	event("person:ann", "repos", "r1", "manage", "delete", "use")
	for _, p := range []string{"alpha", "beta"} {
		event("person:ann", "projects", p, "manage", "delete")
		event("person:ann", "work", p, "manage")
		event("person:ann", "work", p+".*", "create", "manage", "work", "approve")
	}
	event("person:ann", "workspaces", "w1", "manage", "delete")
	event("person:ann", "agents", "w1.*", "create")
	event("person:ann", "agents", "w1.a1", "manage", "delete")
	event("person:ann", "agents", "w1.a2", "manage", "delete")
	event("w1.a1", "work", "ut-1.1", "work")
	event("person:ann", "work", "ut-1.2", "work")
	event("person:bob", "work", "ut-1.3", "work")
	slices.Sort(out)
	return out
}

func TestHandOver_WritesTheExactRowsForTodaysThings(t *testing.T) {
	t.Parallel()
	w := newWorld(t)

	res, err := w.store.HandOver(context.Background(), "person:ann", inProgress)

	require.NoError(t, err)
	want := expected(t)
	assert.Equal(t, want, w.rows(t))
	assert.Equal(t, grant.Result{Person: "person:ann", Added: len(want)}, res)
	who, err := w.store.HandedOver(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "person:ann", who)
}

func TestHandOver_RunningAgainAddsNothingAndANewAgentAddsItsTwoRows(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	_, err := w.store.HandOver(ctx, "person:ann", inProgress)
	require.NoError(t, err)
	before := w.rows(t)

	res, err := w.store.HandOver(ctx, "person:ann", inProgress)
	require.NoError(t, err)
	assert.Equal(t, grant.Result{Person: "person:ann", Present: len(before)}, res)
	assert.Equal(t, before, w.rows(t))

	w.addAgent(t, "a3")
	res, err = w.store.HandOver(ctx, "person:ann", inProgress)
	require.NoError(t, err)
	assert.Equal(t, grant.Result{Person: "person:ann", Added: 2, Present: len(before)}, res)
	assert.Equal(t, len(before)+2, len(w.rows(t)))
	assert.Contains(t, w.rows(t), "person:ann agents:w1.a3:manage event by person:ann")
	assert.Contains(t, w.rows(t), "person:ann agents:w1.a3:delete event by person:ann")
}

func TestHandOver_AnotherPersonIsRefusedAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	_, err := w.store.HandOver(ctx, "person:ann", inProgress)
	require.NoError(t, err)
	before := w.rows(t)

	_, err = w.store.HandOver(ctx, "person:bob", inProgress)

	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	assert.Equal(t, apperror.Conflict, app.Category)
	assert.Equal(t, "already handed over to person:ann", app.Message)
	assert.Equal(t, before, w.rows(t))
}

func TestHandOver_TwoProjectsWithOneNameOnDifferentHostsAreRefusedAndNothingIsWritten(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	other := model.Host{Name: "box2", Endpoint: "unix:///t"}
	require.NoError(t, w.db.Gorm().Create(&other).Error)
	require.NoError(t, w.db.Gorm().Create(&model.Project{Name: "alpha", HostID: other.ID}).Error)

	_, err := w.store.HandOver(context.Background(), "person:ann", inProgress)

	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	assert.Equal(t, apperror.Conflict, app.Category)
	assert.Contains(t, app.Message, "project alpha exists on more than one host")
	assert.Empty(t, w.rows(t))
	who, err := w.store.HandedOver(context.Background())
	require.NoError(t, err)
	assert.Empty(t, who)
}

func TestHandOver_ABdThatCannotBeReadWritesNothing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)

	_, err := w.store.HandOver(context.Background(), "person:ann", failing{})

	require.ErrorContains(t, err, "bd is down")
	assert.Empty(t, w.rows(t))
}

func TestPerson_TakesANameOrAPersonAndRefusesTheRest(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"ann": "person:ann", "person:ann": "person:ann", "a.b@c-d": "person:a.b@c-d"} {
		got, err := grant.Person(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for _, bad := range []string{"", "person:", "-x", "a b", "person:person:ann", "w1.a1 x"} {
		_, err := grant.Person(bad)
		assert.Error(t, err, bad)
	}
}
