package assignment_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/database"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type world struct {
	t     *testing.T
	utena *testsupport.UtenaServer
	c     *api.Client
}

func newWorld(t *testing.T) *world {
	t.Helper()
	// The items here are made without the event grants a real create writes, so this pins log mode: the checks themselves are tested in internal/e2e, in both modes.
	utena := testsupport.NewUtenaServerWith(t, testsupport.Settings{Permissions: "log"})
	w := &world{t: t, utena: utena, c: api.NewClient(utena.URL, utena.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout)}
	ctx := context.Background()
	for _, h := range [][2]string{{"box", "unix:///box"}, {"other", "unix:///other"}} {
		_, err := w.c.AddHost(ctx, h[0], h[1])
		require.NoError(t, err)
	}
	for _, ws := range [][2]string{{"ws-a", "box"}, {"ws-b", "box"}, {"ws-far", "other"}} {
		_, err := w.c.AddWorkspace(ctx, ws[0], ws[1])
		require.NoError(t, err)
	}
	for _, p := range [][2]string{{"alpha", "box"}, {"beta", "box"}, {"gamma", "other"}, {"solo", "other"}} {
		_, err := w.c.AddProject(ctx, p[1], p[0], "", nil)
		require.NoError(t, err)
	}
	utena.Work.Shim.ReplyFor("count", `{"groups":[],"total":0}`, "", 0)
	return w
}

func (w *world) rows() int64 {
	w.t.Helper()
	var n int64
	require.NoError(w.t, w.utena.DB.Gorm().Model(&model.Assignment{}).Count(&n).Error)
	return n
}

func TestStore_Assign_RacingWorkspacesEndWithOneHolderAndNeverAServerError(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var wg sync.WaitGroup
	results := make([]error, 12)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ws := "ws-a"
			if i%2 == 1 {
				ws = "ws-b"
			}
			results[i] = w.c.AssignGoal(context.Background(), ws, "ut-race", "alpha")
		}()
	}
	wg.Wait()

	for _, err := range results {
		if err != nil {
			assert.Equal(t, apperror.Conflict, category(t, err), err)
		}
	}
	assert.EqualValues(t, 1, w.rows())
}

func TestStore_Assign_AUniqueViolationRaisedByTheIndexIsTheHolderNotAServerError(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	store := assignment.NewStore(w.utena.DB)
	g := w.utena.DB.Gorm()
	var wa, wb model.Workspace
	require.NoError(t, g.Where("name = ?", "ws-a").Take(&wa).Error)
	require.NoError(t, g.Where("name = ?", "ws-b").Take(&wb).Error)
	var p model.Project
	require.NoError(t, g.Where("name = ?", "alpha").Take(&p).Error)
	assert.True(t, database.IsDuplicate(func() error {
		require.NoError(t, g.Create(&model.Assignment{HostID: wa.HostID, WorkspaceID: wb.ID, ProjectID: p.ID, Goal: "ut-dup"}).Error)
		return g.Create(&model.Assignment{HostID: wa.HostID, WorkspaceID: wa.ID, ProjectID: p.ID, Goal: "ut-dup"}).Error
	}()))

	tx := g.Begin()
	require.NoError(t, tx.Error)
	require.NoError(t, tx.Create(&model.Assignment{HostID: wa.HostID, WorkspaceID: wb.ID, ProjectID: p.ID, Goal: "ut-1"}).Error)
	result := make(chan error, 1)
	go func() {
		result <- store.Assign(context.Background(), model.Assignment{HostID: wa.HostID, WorkspaceID: wa.ID, ProjectID: p.ID, Goal: "ut-1"})
	}()
	time.Sleep(300 * time.Millisecond)
	require.NoError(t, tx.Commit().Error)

	var held *assignment.HeldError
	require.ErrorAs(t, <-result, &held)
	assert.Equal(t, wb.ID, held.WorkspaceID)
	var n int64
	require.NoError(t, g.Model(&model.Assignment{}).Where("goal = ?", "ut-1").Count(&n).Error)
	assert.EqualValues(t, 1, n)
}

func TestStore_Remove_AProjectOrAWorkspaceWithAGoalIsRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))

	projectErr := w.c.RemoveProject(ctx, "box", "alpha")
	workspaceErr := w.c.RemoveWorkspace(ctx, "ws-a")

	require.Error(t, projectErr)
	assert.Equal(t, apperror.Conflict, category(t, projectErr))
	assert.Equal(t, "project alpha has goals given to workspaces; release them with work release", projectErr.Error())
	require.Error(t, workspaceErr)
	assert.Equal(t, apperror.Conflict, category(t, workspaceErr))
	assert.Equal(t, "workspace ws-a has goals given to it; release them with work release", workspaceErr.Error())

	require.NoError(t, w.c.ReleaseGoal(ctx, "ws-a", "ut-1"))
	assert.NoError(t, w.c.RemoveProject(ctx, "box", "alpha"))
	assert.NoError(t, w.c.RemoveWorkspace(ctx, "ws-a"))
}

func TestStore_Assign_EightWorkspacesRacingForOneGoalEndWithOneHolderAndSevenHeldErrors(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	const racers = 8
	for i := range racers {
		_, err := w.c.AddWorkspace(ctx, fmt.Sprintf("racer-%d", i), "box")
		require.NoError(t, err)
	}
	results := make([]error, racers)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = w.c.AssignGoal(ctx, fmt.Sprintf("racer-%d", i), "ut-one", "alpha")
		}()
	}
	wg.Wait()

	won, held := 0, 0
	for _, err := range results {
		if err == nil {
			won++
			continue
		}
		assert.Equal(t, apperror.Conflict, category(t, err), err)
		held++
	}
	assert.Equal(t, 1, won)
	assert.Equal(t, racers-1, held)
	assert.EqualValues(t, 1, w.rows())
	assert.Less(t, time.Since(start), 5*time.Second, "inside the database timeout")
}

func TestStore_Assign_TwentyDifferentGoalsAtOnceAllSucceed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	const goals = 20
	results := make([]error, goals)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range goals {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = w.c.AssignGoal(context.Background(), "ws-a", fmt.Sprintf("ut-%d", i), "alpha")
		}()
	}
	wg.Wait()

	for i, err := range results {
		assert.NoError(t, err, i)
	}
	assert.EqualValues(t, goals, w.rows())
	assert.Less(t, time.Since(start), 5*time.Second, "inside the database timeout")
}
