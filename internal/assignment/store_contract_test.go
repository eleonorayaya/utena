package assignment_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

func runStoreContract(t *testing.T, newStore func(t *testing.T) assignment.Assignments) {
	row := func(host, ws, project, goal string) model.Assignment {
		return model.Assignment{HostID: host, WorkspaceID: ws, ProjectID: project, Goal: goal}
	}
	cases := map[string]func(t *testing.T, s assignment.Assignments){
		"assign twice for one workspace keeps one row": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			rows, err := s.ByWorkspace(ctx, "w1")
			require.NoError(t, err)
			assert.Len(t, rows, 1)
		},
		"assign again with another project updates the row": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p2", "ut-1")))
			a, err := s.Holder(ctx, "h1", "ut-1")
			require.NoError(t, err)
			assert.Equal(t, "p2", a.ProjectID)
		},
		"another workspace is refused with the holder": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			err := s.Assign(ctx, row("h1", "w2", "p2", "ut-1"))
			var held *assignment.HeldError
			require.ErrorAs(t, err, &held)
			assert.Equal(t, "w1", held.WorkspaceID)
			a, err := s.Holder(ctx, "h1", "ut-1")
			require.NoError(t, err)
			assert.Equal(t, row("h1", "w1", "p1", "ut-1"), model.Assignment{HostID: a.HostID, WorkspaceID: a.WorkspaceID, ProjectID: a.ProjectID, Goal: a.Goal})
		},
		"a goal is unique per host": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.NoError(t, s.Assign(ctx, row("h2", "w3", "p3", "ut-1")))
			a, err := s.Holder(ctx, "h2", "ut-1")
			require.NoError(t, err)
			assert.Equal(t, "w3", a.WorkspaceID)
		},
		"holder of an unassigned goal is not found": func(t *testing.T, s assignment.Assignments) {
			_, err := s.Holder(context.Background(), "h1", "ut-1")
			assert.ErrorIs(t, err, assignment.ErrNotFound)
			_, err = s.ByGoal(context.Background(), "ut-1")
			assert.ErrorIs(t, err, assignment.ErrNotFound)
		},
		"by workspace holds only that workspace's goals": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-2")))
			require.NoError(t, s.Assign(ctx, row("h1", "w2", "p2", "ut-3")))
			rows, err := s.ByWorkspace(ctx, "w1")
			require.NoError(t, err)
			goals := []string{}
			for _, a := range rows {
				goals = append(goals, a.Goal)
			}
			assert.ElementsMatch(t, []string{"ut-1", "ut-2"}, goals)
			none, err := s.ByWorkspace(ctx, "w3")
			require.NoError(t, err)
			assert.Empty(t, none)
		},
		"delete needs the holding workspace": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			assert.ErrorIs(t, s.Delete(ctx, "w2", "h1", "ut-1"), assignment.ErrNotFound)
			require.NoError(t, s.Delete(ctx, "w1", "h1", "ut-1"))
			assert.ErrorIs(t, s.Delete(ctx, "w1", "h1", "ut-1"), assignment.ErrNotFound)
			_, err := s.Holder(ctx, "h1", "ut-1")
			assert.ErrorIs(t, err, assignment.ErrNotFound)
		},
		"set project changes the row and is quiet without one": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.SetProject(ctx, "h1", "ut-1", "p2"))
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.NoError(t, s.SetProject(ctx, "h1", "ut-1", "p2"))
			a, err := s.Holder(ctx, "h1", "ut-1")
			require.NoError(t, err)
			assert.Equal(t, "p2", a.ProjectID)
		},
		"set project of goal changes the goal's row": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.SetProjectOfGoal(ctx, "ut-1", "p2"))
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.NoError(t, s.SetProjectOfGoal(ctx, "ut-1", "p2"))
			a, err := s.ByGoal(ctx, "ut-1")
			require.NoError(t, err)
			assert.Equal(t, "p2", a.ProjectID)
			assert.Equal(t, "w1", a.WorkspaceID)
		},
		"delete is scoped to the host": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			assert.ErrorIs(t, s.Delete(ctx, "w1", "h2", "ut-1"), assignment.ErrNotFound)
			_, err := s.Holder(ctx, "h1", "ut-1")
			require.NoError(t, err)
		},
		"set project is scoped to the host": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.NoError(t, s.Assign(ctx, row("h2", "w3", "p3", "ut-1")))
			require.NoError(t, s.SetProject(ctx, "h1", "ut-1", "p2"))
			a, err := s.Holder(ctx, "h2", "ut-1")
			require.NoError(t, err)
			assert.Equal(t, "p3", a.ProjectID)
		},
		"set project of goal changes every host's row": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.NoError(t, s.Assign(ctx, row("h2", "w3", "p3", "ut-1")))
			require.NoError(t, s.SetProjectOfGoal(ctx, "ut-1", "p2"))
			for _, h := range []string{"h1", "h2"} {
				a, err := s.Holder(ctx, h, "ut-1")
				require.NoError(t, err)
				assert.Equal(t, "p2", a.ProjectID, h)
			}
		},
		"by goal is the first holder when two hosts hold it": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h2", "w3", "p3", "ut-1")))
			time.Sleep(10 * time.Millisecond)
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			a, err := s.ByGoal(ctx, "ut-1")
			require.NoError(t, err)
			assert.Equal(t, "w3", a.WorkspaceID)
		},
		"a refused assign leaves the row as it was": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			require.Error(t, s.Assign(ctx, row("h1", "w2", "p2", "ut-1")))
			a, err := s.Holder(ctx, "h1", "ut-1")
			require.NoError(t, err)
			assert.Equal(t, "p1", a.ProjectID)
			rows, err := s.ByWorkspace(ctx, "w2")
			require.NoError(t, err)
			assert.Empty(t, rows)
		},
		"assign gives the row an id and keeps it on update": func(t *testing.T, s assignment.Assignments) {
			ctx := context.Background()
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p1", "ut-1")))
			first, err := s.Holder(ctx, "h1", "ut-1")
			require.NoError(t, err)
			require.NotEmpty(t, first.ID)
			require.NoError(t, s.Assign(ctx, row("h1", "w1", "p2", "ut-1")))
			second, err := s.Holder(ctx, "h1", "ut-1")
			require.NoError(t, err)
			assert.Equal(t, first.ID, second.ID)
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c(t, newStore(t))
		})
	}
}

func TestFakeStore_Contract(t *testing.T) {
	t.Parallel()
	runStoreContract(t, func(*testing.T) assignment.Assignments { return assignment.NewFakeStore() })
}

func TestStore_Contract(t *testing.T) {
	t.Parallel()
	runStoreContract(t, func(t *testing.T) assignment.Assignments {
		db := testsupport.NewMigratedDB(t)
		g := db.Gorm()
		for _, h := range []string{"h1", "h2"} {
			require.NoError(t, g.Create(&model.Host{ID: h, Name: h, Endpoint: "unix:///" + h}).Error)
		}
		for _, w := range [][2]string{{"w1", "h1"}, {"w2", "h1"}, {"w3", "h2"}} {
			require.NoError(t, g.Create(&model.Workspace{ID: w[0], Name: w[0], HostID: w[1]}).Error)
		}
		for _, p := range [][2]string{{"p1", "h1"}, {"p2", "h1"}, {"p3", "h2"}} {
			require.NoError(t, g.Create(&model.Project{ID: p[0], Name: p[0], Prefix: p[0], HostID: p[1]}).Error)
		}
		return assignment.NewStore(db)
	})
}

func TestFakeStore_FailMakesEveryCallReturnTheErrorAndCallsAreRecorded(t *testing.T) {
	t.Parallel()
	f := assignment.NewFakeStore()
	boom := errors.New("boom")
	f.Fail(boom)
	ctx := context.Background()

	assert.ErrorIs(t, f.Assign(ctx, model.Assignment{HostID: "h1", WorkspaceID: "w1", Goal: "ut-1"}), boom)
	_, err := f.Holder(ctx, "h1", "ut-1")
	assert.ErrorIs(t, err, boom)
	_, err = f.ByWorkspace(ctx, "w1")
	assert.ErrorIs(t, err, boom)
	assert.Equal(t, []string{"assign", "holder", "byworkspace"}, f.Calls())

	f.Fail(nil)
	require.NoError(t, f.Assign(ctx, model.Assignment{HostID: "h1", WorkspaceID: "w1", Goal: "ut-1"}))
}
