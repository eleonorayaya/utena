package assignment_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/person"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func categoryOf(t *testing.T, err error) apperror.Category {
	t.Helper()
	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	return app.Category
}

func runProjectsContract(t *testing.T, newProjects func(t *testing.T) (assignment.Projects, func(model.Project))) {
	cases := map[string]func(t *testing.T, s assignment.Projects, add func(model.Project)){
		"named finds a project by name": func(t *testing.T, s assignment.Projects, add func(model.Project)) {
			add(model.Project{ID: "p1", Name: "alpha", Prefix: "al", HostID: "h1"})
			p, err := s.Named(context.Background(), "alpha")
			require.NoError(t, err)
			assert.Equal(t, "p1", p.ID)
			assert.Equal(t, "al", p.Prefix)
		},
		"named of an unknown project is not found": func(t *testing.T, s assignment.Projects, _ func(model.Project)) {
			_, err := s.Named(context.Background(), "alpha")
			assert.Equal(t, apperror.NotFound, categoryOf(t, err))
		},
		"named of an invalid name is invalid": func(t *testing.T, s assignment.Projects, _ func(model.Project)) {
			_, err := s.Named(context.Background(), "Not Valid")
			assert.Equal(t, apperror.Invalid, categoryOf(t, err))
		},
		"find is scoped to the host": func(t *testing.T, s assignment.Projects, add func(model.Project)) {
			add(model.Project{ID: "p1", Name: "alpha", HostID: "h1"})
			add(model.Project{ID: "p2", Name: "alpha", HostID: "h2"})
			p, err := s.Find(context.Background(), model.Host{ID: "h2", Name: "two"}, "alpha")
			require.NoError(t, err)
			assert.Equal(t, "p2", p.ID)
		},
		"find of a project not on the host is not found": func(t *testing.T, s assignment.Projects, add func(model.Project)) {
			add(model.Project{ID: "p1", Name: "alpha", HostID: "h1"})
			_, err := s.Find(context.Background(), model.Host{ID: "h2", Name: "two"}, "alpha")
			assert.Equal(t, apperror.NotFound, categoryOf(t, err))
			assert.ErrorContains(t, err, "two")
		},
		"find of an invalid name is invalid": func(t *testing.T, s assignment.Projects, _ func(model.Project)) {
			_, err := s.Find(context.Background(), model.Host{ID: "h1", Name: "one"}, "Not Valid")
			assert.Equal(t, apperror.Invalid, categoryOf(t, err))
		},
		"by ids returns the named projects keyed by id": func(t *testing.T, s assignment.Projects, add func(model.Project)) {
			add(model.Project{ID: "p1", Name: "alpha", HostID: "h1"})
			add(model.Project{ID: "p2", Name: "beta", HostID: "h1"})
			add(model.Project{ID: "p3", Name: "gamma", HostID: "h1"})
			got, err := s.ByIDs(context.Background(), []string{"p1", "p3", "missing"})
			require.NoError(t, err)
			require.Len(t, got, 2)
			assert.Equal(t, "alpha", got["p1"].Name)
			assert.Equal(t, "gamma", got["p3"].Name)
		},
		"by ids of none is an empty map": func(t *testing.T, s assignment.Projects, _ func(model.Project)) {
			got, err := s.ByIDs(context.Background(), nil)
			require.NoError(t, err)
			assert.NotNil(t, got)
			assert.Empty(t, got)
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, add := newProjects(t)
			c(t, s, add)
		})
	}
}

func TestFakeProjects_Contract(t *testing.T) {
	t.Parallel()
	runProjectsContract(t, func(*testing.T) (assignment.Projects, func(model.Project)) {
		f := assignment.NewFakeProjects()
		return f, f.Add
	})
}

func TestStore_ProjectsContract(t *testing.T) {
	t.Parallel()
	runProjectsContract(t, func(t *testing.T) (assignment.Projects, func(model.Project)) {
		db := testsupport.NewMigratedDB(t)
		for _, h := range []string{"h1", "h2"} {
			require.NoError(t, db.Gorm().Create(&model.Host{ID: h, Name: h, Endpoint: "unix:///" + h}).Error)
		}
		store := project.NewStore(db)
		add := func(p model.Project) { require.NoError(t, store.Create(context.Background(), &p, nil)) }
		return project.NewService(store, nil, nil, nil, nil), add
	})
}

func runPeopleContract(t *testing.T, newPeople func(t *testing.T) assignment.People) {
	cases := map[string]func(t *testing.T, s assignment.People){
		"a name nobody signed in with is unknown": func(t *testing.T, s assignment.People) {
			known, err := s.Known(context.Background(), "ann")
			require.NoError(t, err)
			assert.False(t, known)
		},
		"a name that signed in is known": func(t *testing.T, s assignment.People) {
			ctx := context.Background()
			require.NoError(t, s.Seen(ctx, "ann", "sub-1"))
			known, err := s.Known(ctx, "ann")
			require.NoError(t, err)
			assert.True(t, known)
			other, err := s.Known(ctx, "bob")
			require.NoError(t, err)
			assert.False(t, other)
		},
		"seen again with or without a subject keeps the name known": func(t *testing.T, s assignment.People) {
			ctx := context.Background()
			require.NoError(t, s.Seen(ctx, "ann", "sub-1"))
			require.NoError(t, s.Seen(ctx, "ann", ""))
			known, err := s.Known(ctx, "ann")
			require.NoError(t, err)
			assert.True(t, known)
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c(t, newPeople(t))
		})
	}
}

func TestFakePeople_Contract(t *testing.T) {
	t.Parallel()
	runPeopleContract(t, func(*testing.T) assignment.People { return assignment.NewFakePeople() })
}

func TestStore_PeopleContract(t *testing.T) {
	t.Parallel()
	runPeopleContract(t, func(t *testing.T) assignment.People {
		return person.NewService(person.NewStore(testsupport.NewMigratedDB(t)), func() time.Time { return time.Now().UTC() })
	})
}

func TestFakeProjectsAndPeople_FailMakesEveryCallReturnTheErrorAndCallsAreRecorded(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	ctx := context.Background()

	projects := assignment.NewFakeProjects()
	projects.Fail(boom)
	_, err := projects.Named(ctx, "alpha")
	assert.ErrorIs(t, err, boom)
	_, err = projects.ByIDs(ctx, []string{"p1"})
	assert.ErrorIs(t, err, boom)
	_, err = projects.Find(ctx, model.Host{ID: "h1"}, "alpha")
	assert.ErrorIs(t, err, boom)
	assert.Equal(t, []string{"named", "byids", "find"}, projects.Calls())

	people := assignment.NewFakePeople()
	people.Fail(boom)
	assert.ErrorIs(t, people.Seen(ctx, "ann", ""), boom)
	_, err = people.Known(ctx, "ann")
	assert.ErrorIs(t, err, boom)
	assert.Equal(t, []string{"seen", "known"}, people.Calls())
	people.Fail(nil)
	require.NoError(t, people.Seen(ctx, "ann", ""))
}
