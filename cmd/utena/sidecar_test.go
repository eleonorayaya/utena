package main

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/eleonorayaya/utena/internal/bd"
)

type sidecar struct {
	fake  *bd.FakeServe
	ready atomic.Int32
	// issues, when set, is the reply to a list of issues; issuesStatus replaces its status when set.
	issues       atomic.Pointer[string]
	issuesStatus atomic.Int32
}

func newSidecar(t *testing.T) *sidecar {
	t.Helper()
	s := &sidecar{}
	s.ready.Store(http.StatusOK)
	s.fake = bd.NewFakeServe(t, func(r bd.Seen) bd.Reply {
		if r.Path == "/ready" {
			return bd.Reply{Status: int(s.ready.Load()), Body: `{"items":[]}`}
		}
		if r.Path == "/issues" {
			if status := int(s.issuesStatus.Load()); status != 0 {
				return bd.Reply{Status: status, Body: `{"error":"down"}`}
			}
			if body := s.issues.Load(); body != nil {
				return bd.Reply{Status: http.StatusOK, Body: *body}
			}
		}
		return bd.Reply{Status: http.StatusOK, Body: `{"items":[]}`}
	})
	return s
}

func (s *sidecar) addr() string { return s.fake.Work.ServeAddr }

func (s *sidecar) vars() map[string]string {
	return map[string]string{
		"UTENA_WORK_DIR":        s.fake.Work.Dir,
		"UTENA_WORK_SERVE_ADDR": s.addr(),
	}
}

func (s *sidecar) saw(call string) bool {
	for _, r := range s.fake.Requests() {
		if r.Method+" "+r.Path == call {
			return true
		}
	}
	return false
}
