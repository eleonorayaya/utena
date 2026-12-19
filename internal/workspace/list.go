package workspace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/rex"
)

const (
	StateRunning = "running"
	StateStopped = "stopped"
	StateUnknown = "unknown"
)

type Entry struct {
	Name     string
	Host     string
	State    string
	Endpoint string
}

type HostFailure struct {
	Host string
	Err  error
}

type HostsError struct {
	Failures []HostFailure
}

func (e *HostsError) Error() string {
	parts := make([]string, 0, len(e.Failures))
	for _, f := range e.Failures {
		parts = append(parts, fmt.Sprintf("host %s: %v", f.Host, f.Err))
	}
	return strings.Join(parts, "; ")
}

func (s *Service) List(ctx context.Context, host string) ([]Entry, error) {
	if err := s.requireServer(); err != nil {
		return nil, err
	}
	rows, err := s.api.ListWorkspaces(ctx)
	if err != nil {
		return nil, serverError("server", err)
	}
	byHost := map[string][]api.Workspace{}
	var hosts []string
	for _, w := range rows {
		if host != "" && w.Host != host {
			continue
		}
		if _, ok := byHost[w.Host]; !ok {
			hosts = append(hosts, w.Host)
		}
		byHost[w.Host] = append(byHost[w.Host], w)
	}
	slices.Sort(hosts)

	var entries []Entry
	var failures []HostFailure
	for _, name := range hosts {
		workspaces := byHost[name]
		sessions, err := s.client.ListSessions(ctx, rex.Target{Server: workspaces[0].Endpoint})
		if err != nil {
			failures = append(failures, HostFailure{Host: name, Err: classifyStep("list", err)})
		}
		for _, w := range workspaces {
			state := StateUnknown
			if err == nil {
				state = StateStopped
				if hasSession(sessions, w.Name) {
					state = StateRunning
				}
			}
			entries = append(entries, Entry{Name: w.Name, Host: name, State: state, Endpoint: w.Endpoint})
		}
	}
	slices.SortFunc(entries, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	if len(failures) > 0 {
		return entries, &HostsError{Failures: failures}
	}
	return entries, nil
}
