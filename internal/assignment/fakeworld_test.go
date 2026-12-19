package assignment_test

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type fakeWorld struct {
	t      *testing.T
	server *testsupport.AssignmentServer
	work   *testsupport.FakeWork
	c      *api.Client
}

func newFakeWorld(t *testing.T) *fakeWorld {
	t.Helper()
	// The items here are made without the event grants a real create writes, so this pins log mode: the checks themselves are tested in internal/e2e, in both modes.
	work := testsupport.NewFakeWork(t)
	srv := testsupport.NewAssignmentServer(t, testsupport.Settings{Permissions: "log"}, work)
	for _, h := range []string{"box", "other"} {
		srv.AddHost(t, h)
	}
	for _, ws := range [][2]string{{"ws-a", "box"}, {"ws-b", "box"}, {"ws-far", "other"}} {
		srv.AddWorkspace(ws[0], ws[1])
	}
	for _, p := range [][2]string{{"alpha", "box"}, {"beta", "box"}, {"gamma", "other"}, {"solo", "other"}} {
		srv.AddProject(p[0], p[1])
	}
	work.BD.ReplyFor("count", `{"groups":[],"total":0}`, "", 0)
	return &fakeWorld{t: t, server: srv, work: work, c: api.NewClient(srv.URL, srv.HTTP, testsupport.PatientTimeout, testsupport.PatientTimeout)}
}

func (w *fakeWorld) agent(ws, name string, tags ...string) {
	w.t.Helper()
	w.server.AddAgent(ws, name, tags...)
}

func (w *fakeWorld) rows() int64 { return int64(w.server.Stores.Assignments.Len()) }
