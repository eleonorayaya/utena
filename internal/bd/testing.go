package bd

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// T is the part of *testing.T the shim needs; a test can pass a recorder.
type T interface {
	Helper()
	TempDir() string
	Cleanup(func())
	Errorf(format string, args ...any)
}

// Call is one call the shim accepted.
type Call struct {
	Args []string
	// Env holds the BEADS_*, BD_* and DO_NOT_TRACK variables of the call.
	Env map[string]string
}

// Shim is a script that stands in for bd. It never runs a real bd. It refuses
// (exit 97) a call that could reach a real server.
type Shim struct {
	t        T
	path     string
	state    string
	mu       sync.Mutex
	expected bool
}

const shimRefusalStatus = 97

// NewShim writes the script into t.TempDir(). A refusal the test did not
// declare with ExpectRefusals is reported with t.Errorf at cleanup.
func NewShim(t T) *Shim {
	t.Helper()
	dir := t.TempDir()
	s := &Shim{t: t, path: filepath.Join(dir, "bd"), state: filepath.Join(dir, "state")}
	if err := os.MkdirAll(filepath.Join(s.state, "calls"), 0o700); err != nil {
		t.Errorf("bd shim: %v", err)
		return s
	}
	if err := os.WriteFile(s.path, []byte(shimScript(s.state)), 0o700); err != nil {
		t.Errorf("bd shim: %v", err)
	}
	t.Cleanup(func() {
		s.mu.Lock()
		expected := s.expected
		s.mu.Unlock()
		if refusals := s.Refusals(); len(refusals) > 0 && !expected {
			t.Errorf("the bd shim refused a call the test did not expect to be refused: %s", strings.Join(refusals, "; "))
		}
	})
	return s
}

// Path is the shim's absolute path.
func (s *Shim) Path() string { return s.path }

// Reply sets the canned reply of every accepted call.
func (s *Shim) Reply(stdout, stderr string, status int) {
	s.t.Helper()
	s.writeState("stdout", stdout)
	s.writeState("stderr", stderr)
	s.writeState("status", strconv.Itoa(status))
}

// BlockUntilKilled makes accepted calls record themselves and then wait.
func (s *Shim) BlockUntilKilled() {
	s.t.Helper()
	s.writeState("block", "")
}

// ExpectRefusals declares that this test makes the shim refuse calls.
func (s *Shim) ExpectRefusals() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expected = true
}

// Calls returns the accepted calls, oldest first.
func (s *Shim) Calls() []Call {
	entries, err := os.ReadDir(filepath.Join(s.state, "calls"))
	if err != nil {
		return nil
	}
	var nums []int
	for _, e := range entries {
		n, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(s.state, "calls", e.Name(), "done")); err == nil {
			nums = append(nums, n)
		}
	}
	sort.Ints(nums)
	calls := make([]Call, 0, len(nums))
	for _, n := range nums {
		dir := filepath.Join(s.state, "calls", strconv.Itoa(n))
		call := Call{Env: map[string]string{}}
		if data, err := os.ReadFile(filepath.Join(dir, "args")); err == nil && len(data) > 0 {
			call.Args = strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
		}
		if data, err := os.ReadFile(filepath.Join(dir, "env")); err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				if k, v, ok := strings.Cut(line, "="); ok {
					call.Env[k] = v
				}
			}
		}
		calls = append(calls, call)
	}
	return calls
}

// Refusals returns the reasons of the calls the shim refused.
func (s *Shim) Refusals() []string {
	data, err := os.ReadFile(filepath.Join(s.state, "refusals"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func (s *Shim) writeState(name, content string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.state, name), []byte(content), 0o600); err != nil {
		s.t.Errorf("bd shim: %v", err)
	}
}

func shimScript(state string) string {
	quoted := "'" + strings.ReplaceAll(state, "'", "'\\''") + "'"
	return `#!/bin/sh
# utena bd shim: never runs a real bd
PATH=/usr/bin:/bin
D=` + quoted + `
RE='(^|[:=[:space:]])3308([^0-9]|$)'
refuse() {
	printf '%s\n' "$1" >> "$D/refusals"
	printf 'bd shim: refused: %s\n' "$1" >&2
	exit ` + strconv.Itoa(shimRefusalStatus) + `
}
[ "$BEADS_DOLT_SHARED_SERVER" = 1 ] || refuse 'BEADS_DOLT_SHARED_SERVER is not 1'
[ -n "$BEADS_SHARED_SERVER_DIR" ] || refuse 'BEADS_SHARED_SERVER_DIR is unset or empty'
[ -n "$BEADS_DOLT_SERVER_PORT" ] || refuse 'BEADS_DOLT_SERVER_PORT is unset or empty'
[ "$DO_NOT_TRACK" = 1 ] || refuse 'DO_NOT_TRACK is not 1'
[ -z "${BEADS_DIR+x}" ] || refuse 'BEADS_DIR is set'
[ -z "${BEADS_ACTOR+x}" ] || refuse 'BEADS_ACTOR is set'
[ "$BEADS_DOLT_SERVER_PORT" != 3308 ] || refuse 'BEADS_DOLT_SERVER_PORT is 3308'
for a in "$@"; do
	if printf '%s\n' "$a" | grep -Eq "$RE"; then refuse "an argument reaches port 3308: $a"; fi
done
if env | grep -Eq "$RE"; then refuse 'an environment value reaches port 3308'; fi
n=1
while ! mkdir "$D/calls/$n" 2>/dev/null; do n=$((n+1)); done
c="$D/calls/$n"
: > "$c/args"
if [ $# -gt 0 ]; then printf '%s\0' "$@" > "$c/args"; fi
env | grep -E '^(BEADS_|BD_|DO_NOT_TRACK=)' > "$c/env"
: > "$c/done"
if [ -f "$D/block" ]; then exec sleep 3600; fi
if [ -f "$D/stdout" ]; then cat "$D/stdout"; fi
if [ -f "$D/stderr" ]; then cat "$D/stderr" >&2; fi
s=0
if [ -f "$D/status" ]; then s=$(cat "$D/status"); fi
exit "$s"
`
}
