package assignment_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/identity"
	"github.com/eleonorayaya/utena/internal/roster"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

var _ assignment.Roster = (*roster.FakeRoster)(nil)

type rosterHarness struct {
	roster       assignment.Roster
	addWorkspace func(t *testing.T, name, host, endpoint string)
	addAgent     func(t *testing.T, workspace, name, session string, tags ...string)
	signer       *identity.Signer
}

func appCategory(t *testing.T, err error) apperror.Category {
	t.Helper()
	var e *apperror.Error
	require.ErrorAs(t, err, &e)
	return e.Category
}

func runRosterContract(t *testing.T, newHarness func(t *testing.T) rosterHarness) {
	ctx := context.Background()
	cases := map[string]func(t *testing.T, h rosterHarness){
		"find returns the workspace and an unknown one is not found": func(t *testing.T, h rosterHarness) {
			h.addWorkspace(t, "ws-a", "h1", "unix:///h1")
			w, err := h.roster.Find(ctx, "ws-a")
			require.NoError(t, err)
			assert.Equal(t, "ws-a", w.Name)
			assert.NotEmpty(t, w.ID)
			_, err = h.roster.Find(ctx, "ws-missing")
			assert.Equal(t, apperror.NotFound, appCategory(t, err))
		},
		"by ids maps the ids it has and leaves the others out": func(t *testing.T, h rosterHarness) {
			h.addWorkspace(t, "ws-a", "h1", "unix:///h1")
			h.addWorkspace(t, "ws-b", "h1", "unix:///h1")
			a, err := h.roster.Find(ctx, "ws-a")
			require.NoError(t, err)
			got, err := h.roster.ByIDs(ctx, []string{a.ID, "no-such-id"})
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, "ws-a", got[a.ID].Name)
			got, err = h.roster.ByIDs(ctx, nil)
			require.NoError(t, err)
			assert.Empty(t, got)
		},
		"list workspaces is sorted by name with the host name and endpoint": func(t *testing.T, h rosterHarness) {
			h.addWorkspace(t, "ws-b", "h2", "unix:///h2")
			h.addWorkspace(t, "ws-a", "h1", "unix:///h1")
			got, err := h.roster.ListWorkspaces(ctx)
			require.NoError(t, err)
			assert.Equal(t, []api.Workspace{{Name: "ws-a", Host: "h1", Endpoint: "unix:///h1"}, {Name: "ws-b", Host: "h2", Endpoint: "unix:///h2"}}, got)
		},
		"list agents is sorted by name with sorted tags and only the workspace's own": func(t *testing.T, h rosterHarness) {
			h.addWorkspace(t, "ws-a", "h1", "unix:///h1")
			h.addWorkspace(t, "ws-b", "h1", "unix:///h1")
			h.addAgent(t, "ws-a", "zed", "", "reviewer", "lead")
			h.addAgent(t, "ws-a", "amy", "")
			h.addAgent(t, "ws-b", "bob", "")
			got, err := h.roster.ListAgents(ctx, "ws-a")
			require.NoError(t, err)
			require.Len(t, got, 2)
			assert.Equal(t, "amy", got[0].Name)
			assert.Equal(t, "zed", got[1].Name)
			assert.Equal(t, []string{"lead", "reviewer"}, got[1].Tags)
			assert.Equal(t, "claude", got[1].Kind)
		},
		"list agents of an unknown workspace is not found": func(t *testing.T, h rosterHarness) {
			_, err := h.roster.ListAgents(ctx, "ws-missing")
			assert.Equal(t, apperror.NotFound, appCategory(t, err))
		},
		"check token judges the presented token against the agent's session": func(t *testing.T, h rosterHarness) {
			h.addWorkspace(t, "ws-a", "h1", "unix:///h1")
			h.addAgent(t, "ws-a", "amy", "sess-1")
			h.addAgent(t, "ws-a", "bob", "")
			good := h.signer.Token("ws-a", "amy", "sess-1")
			for _, c := range []struct {
				agent, token string
				want         identity.Outcome
			}{
				{"amy", good, identity.OK},
				{"amy", "", identity.Missing},
				{"amy", "not-it", identity.Wrong},
				{"amy", h.signer.Token("ws-a", "amy", "other"), identity.Wrong},
				{"bob", good, identity.Wrong},
				{"nobody", good, identity.Wrong},
			} {
				got, err := h.roster.CheckToken(ctx, "ws-a", c.agent, c.token)
				require.NoError(t, err, c.agent)
				assert.Equal(t, c.want, got, c.agent)
			}
		},
		"check token of an unknown workspace is not found": func(t *testing.T, h rosterHarness) {
			_, err := h.roster.CheckToken(ctx, "ws-missing", "amy", "x")
			assert.Equal(t, apperror.NotFound, appCategory(t, err))
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t, newHarness(t))
		})
	}
}

func TestFakeRoster_Contract(t *testing.T) {
	t.Parallel()
	runRosterContract(t, func(t *testing.T) rosterHarness {
		signer := identity.NewSigner(testsupport.IdentityKey)
		f := roster.NewFakeRoster(signer)
		return rosterHarness{
			roster:       f,
			signer:       signer,
			addWorkspace: func(_ *testing.T, name, host, endpoint string) { f.AddWorkspace(name, host, endpoint) },
			addAgent: func(_ *testing.T, ws, name, session string, tags ...string) {
				f.AddAgent(ws, name, "claude", session, tags...)
			},
		}
	})
}

func TestRoster_Contract(t *testing.T) {
	t.Parallel()
	runRosterContract(t, func(t *testing.T) rosterHarness {
		db := testsupport.NewMigratedDB(t)
		ctx := context.Background()
		hosts := host.NewService(host.NewStore(db))
		signer := identity.NewSigner(testsupport.IdentityKey)
		svc := roster.NewService(roster.NewStore(db), hosts).WithIdentity(signer)
		known := map[string]bool{}
		return rosterHarness{
			roster: svc,
			signer: signer,
			addWorkspace: func(t *testing.T, name, hostName, endpoint string) {
				if !known[hostName] {
					_, err := hosts.Create(ctx, hostName, endpoint)
					require.NoError(t, err)
					known[hostName] = true
				}
				_, err := svc.CreateWorkspace(ctx, name, hostName)
				require.NoError(t, err)
			},
			addAgent: func(t *testing.T, ws, name, session string, tags ...string) {
				req := api.CreateAgentRequest{Name: name, Kind: "claude", Tags: tags}
				if session != "" {
					req.ConversationID = &session
				}
				_, err := svc.CreateAgent(ctx, ws, req)
				require.NoError(t, err)
			},
		}
	})
}

func TestFakeRoster_FailMakesEveryCallReturnTheErrorAndCallsAreRecorded(t *testing.T) {
	t.Parallel()
	f := roster.NewFakeRoster(identity.NewSigner(testsupport.IdentityKey))
	boom := errors.New("boom")
	f.Fail(boom)
	ctx := context.Background()

	_, err := f.Find(ctx, "ws-a")
	assert.ErrorIs(t, err, boom)
	_, err = f.ListWorkspaces(ctx)
	assert.ErrorIs(t, err, boom)
	_, err = f.CheckToken(ctx, "ws-a", "amy", "x")
	assert.ErrorIs(t, err, boom)
	assert.Equal(t, []string{"find", "listworkspaces", "checktoken"}, f.Calls())

	f.Fail(nil)
	f.AddWorkspace("ws-a", "h1", "unix:///h1")
	_, err = f.Find(ctx, "ws-a")
	require.NoError(t, err)
}
