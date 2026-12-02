package main

import (
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const stepID = "session:step"

type stepFake struct {
	ls   func() ([]byte, error)
	open func() ([]byte, error)
	run  func(script string) ([]byte, error)
	kill func(id string) ([]byte, error)
}

func verb(args []string) string {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-S":
			i++
		case strings.HasPrefix(args[i], "-"):
		default:
			return args[i]
		}
	}
	return ""
}

func (f stepFake) runner() *rex.FakeRunner {
	return &rex.FakeRunner{OnRun: func(args []string) ([]byte, error) {
		switch verb(args) {
		case "ls":
			if f.ls != nil {
				return f.ls()
			}
			return []byte(`{"sessions":[]}`), nil
		case "new":
			if f.open != nil {
				return f.open()
			}
			return []byte(`{"session_id":"` + stepID + `"}`), nil
		case "run":
			if f.run != nil {
				return f.run(args[slices.Index(args, "-c")+1])
			}
		case "kill":
			if f.kill != nil {
				return f.kill(args[slices.Index(args, "kill")+1])
			}
		}
		return nil, nil
	}}
}

func runFailing(status int, stderr string) func(string) ([]byte, error) {
	return func(string) ([]byte, error) { return nil, &rex.ExitError{Status: status, Stderr: stderr} }
}

func verbs(calls [][]string) []string {
	out := make([]string, len(calls))
	for i, c := range calls {
		out[i] = verb(c)
	}
	return out
}

func killed(calls [][]string) []string {
	var ids []string
	for _, c := range calls {
		if verb(c) == "kill" {
			ids = append(ids, c[slices.Index(c, "kill")+1])
		}
	}
	return ids
}

func runTargets(calls [][]string) []string {
	var ids []string
	for _, c := range calls {
		if verb(c) == "run" {
			ids = append(ids, c[slices.Index(c, "-s")+1])
		}
	}
	return ids
}

var stepCommands = map[string][]string{
	"new":      {"new", "demo"},
	"checkout": {"checkout", "-w", "demo", "/a/r"},
	"rm":       {"rm", "demo"},
}

func withNames(names ...string) func() ([]byte, error) {
	return func() ([]byte, error) {
		var parts []string
		for i, n := range names {
			parts = append(parts, `{"session_id":"session:`+string(rune('a'+i))+`","label":"`+n+`"}`)
		}
		return []byte(`{"sessions":[` + strings.Join(parts, ",") + `]}`), nil
	}
}

func sessionsReply(labels ...string) func() ([]byte, error) {
	var parts []string
	for _, l := range labels {
		if l == "" {
			parts = append(parts, `{"session_id":"x"}`)
		} else {
			parts = append(parts, `{"session_id":"x","label":"`+l+`"}`)
		}
	}
	return func() ([]byte, error) { return []byte(`{"sessions":[` + strings.Join(parts, ",") + `]}`), nil }
}
