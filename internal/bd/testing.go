package bd

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/execfile"
)

type T interface {
	Helper()
	TempDir() string
	Cleanup(func())
	Errorf(format string, args ...any)
}

type Call struct {
	Args []string
	Env  map[string]string
	Dir  string
}

type Shim struct {
	t        T
	path     string
	state    string
	mu       sync.Mutex
	expected bool
	rules    int
}

const shimRefusalStatus = 97

func NewShim(t T) *Shim {
	t.Helper()
	dir := t.TempDir()
	s := &Shim{t: t, path: filepath.Join(dir, "bd"), state: filepath.Join(dir, "state")}
	if err := os.MkdirAll(filepath.Join(s.state, "calls"), 0o700); err != nil {
		t.Errorf("bd shim: %v", err)
		return s
	}
	if err := os.MkdirAll(filepath.Join(s.state, "events"), 0o700); err != nil {
		t.Errorf("bd shim: %v", err)
		return s
	}
	if err := execfile.Write(s.path, []byte(shimScript())); err != nil {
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

func (s *Shim) Path() string { return s.path }

func (s *Shim) Reply(stdout, stderr string, status int) {
	s.t.Helper()
	s.writeState("stdout", stdout)
	s.writeState("stderr", stderr)
	s.writeState("status", strconv.Itoa(status))
}

func (s *Shim) ReplyFor(subcommand, stdout, stderr string, status int) {
	s.t.Helper()
	s.writeState("for-"+subcommand+"-stdout", stdout)
	s.writeState("for-"+subcommand+"-stderr", stderr)
	s.writeState("for-"+subcommand+"-status", strconv.Itoa(status))
}

func (s *Shim) ReplyWhen(args []string, stdout, stderr string, status int) {
	s.t.Helper()
	s.mu.Lock()
	s.rules++
	n := s.rules
	s.mu.Unlock()
	prefix := "when-" + strconv.Itoa(n) + "-"
	s.writeState(prefix+"stdout", stdout)
	s.writeState(prefix+"stderr", stderr)
	s.writeState(prefix+"status", strconv.Itoa(status))
	s.writeState(prefix+"key", joinKey(args))
}

func (s *Shim) Rendezvous(n int, timeout time.Duration) {
	s.t.Helper()
	s.ExpectRefusals()
	s.writeState("rendezvous", strconv.Itoa(n))
	s.writeState("rendezvous-wait", strconv.Itoa(int(timeout/(20*time.Millisecond))))
}

type Span struct {
	Args  []string
	Start int
	End   int
}

func (s *Shim) Spans() []Span {
	entries, err := os.ReadDir(filepath.Join(s.state, "calls"))
	if err != nil {
		return nil
	}
	var spans []Span
	for _, e := range entries {
		dir := filepath.Join(s.state, "calls", e.Name())
		start, err1 := os.ReadFile(filepath.Join(dir, "start"))
		end, err2 := os.ReadFile(filepath.Join(dir, "end"))
		args, _ := os.ReadFile(filepath.Join(dir, "args"))
		if err1 != nil || err2 != nil {
			continue
		}
		span := Span{}
		span.Start, _ = strconv.Atoi(string(start))
		span.End, _ = strconv.Atoi(string(end))
		if len(args) > 0 {
			span.Args = strings.Split(strings.TrimSuffix(string(args), "\x00"), "\x00")
		}
		spans = append(spans, span)
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
	return spans
}

func (s *Shim) MaxOverlap() int {
	spans := s.Spans()
	most := 0
	for _, a := range spans {
		running := 0
		for _, b := range spans {
			if b.Start <= a.Start && b.End > a.Start {
				running++
			}
		}
		most = max(most, running)
	}
	return most
}

func joinKey(args []string) string {
	var b strings.Builder
	for _, a := range args {
		b.WriteString(a)
		b.WriteByte(0x1f)
	}
	return b.String()
}

func (s *Shim) WriteOnInit(database string) {
	s.t.Helper()
	s.writeState("init-db", database)
}

func (s *Shim) BlockUntilKilled() {
	s.t.Helper()
	s.writeState("block", "")
}

func (s *Shim) ExpectRefusals() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expected = true
}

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
		if data, err := os.ReadFile(filepath.Join(dir, "dir")); err == nil {
			call.Dir = strings.TrimSuffix(string(data), "\n")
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

func (s *Shim) Refusals() []string {
	data, err := os.ReadFile(filepath.Join(s.state, "refusals"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func (s *Shim) writeState(name, content string) {
	s.t.Helper()
	// Written aside and renamed, so a bd call that runs meanwhile reads the old reply or the new one whole, never an empty or half-written file.
	tmp := filepath.Join(s.state, ".tmp-"+name)
	if err := os.WriteFile(tmp, []byte(content), 0o600); err != nil {
		s.t.Errorf("bd shim: %v", err)
		return
	}
	if err := os.Rename(tmp, filepath.Join(s.state, name)); err != nil {
		s.t.Errorf("bd shim: %v", err)
	}
}

func shimScript() string {
	return `#!/bin/sh
# utena bd shim: never runs a real bd
PATH=/usr/bin:/bin
D=${0%/*}/state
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
claim() { k=1; while ! ( set -C; : > "$1/$k.lock" ) 2>/dev/null; do k=$((k+1)); done; }
claim "$D/calls"
n=$k
mkdir "$D/calls/$n"
c="$D/calls/$n"
claim "$D/events"
printf '%s' "$k" > "$c/start"
if [ -f "$D/rendezvous" ]; then
	want=$(cat "$D/rendezvous")
	limit=$(cat "$D/rendezvous-wait")
	waited=0
	while [ "$(ls "$D"/calls/*/start 2>/dev/null | wc -l | tr -d ' ')" -lt "$want" ]; do
		waited=$((waited+1))
		[ "$waited" -le "$limit" ] || refuse 'the rendezvous timed out'
		sleep 0.02
	done
fi
: > "$c/args"
if [ $# -gt 0 ]; then printf '%s\0' "$@" > "$c/args"; fi
pwd > "$c/dir"
env | grep -E '^(BEADS_|BD_|DO_NOT_TRACK=)' > "$c/env"
: > "$c/done"
if [ -f "$D/block" ]; then exec sleep 3600; fi
first=$1
if [ "$1" = "--actor" ] && [ "$3" = "-C" ]; then shift 4; fi
sub=$1
case "$sub" in *[!a-z0-9-]*) sub= ;; esac
p="$D/"
if [ -n "$sub" ] && [ -f "$D/for-$sub-status" ]; then p="$D/for-$sub-"; fi
key=$(printf '%s\037' "$@")
i=1
best=-1
while [ -f "$D/when-$i-key" ]; do
	rk=$(cat "$D/when-$i-key")
	case "$key" in
	"$rk"*)
		if [ ${#rk} -ge "$best" ]; then best=${#rk}; p="$D/when-$i-"; fi
		;;
	esac
	i=$((i+1))
done
if [ -f "${p}stdout" ]; then cat "${p}stdout"; fi
if [ -f "${p}stderr" ]; then cat "${p}stderr" >&2; fi
s=0
if [ -f "${p}status" ]; then s=$(cat "${p}status"); fi
if [ "$first" = init ] && [ "$s" = 0 ] && [ -f "$D/init-db" ]; then
	mkdir -p .beads
	printf '{"dolt_database": "%s"}\n' "$(cat "$D/init-db")" > .beads/metadata.json
fi
claim "$D/events"
printf '%s' "$k" > "$c/end"
exit "$s"
`
}

const FakeServeContext = `{"api_version":"v0","database":"ut","capabilities":["issues.get","issues.list","issues.create","issues.update","issues.claim","issues.release","issues.close","ready.list","issues.count","dependencies.add","dependencies.remove","dependencies.blocking","issues.batchApply","extra.thing"]}`

type Seen struct {
	Method string
	Path   string
	Query  url.Values
	Body   string
	Auth   string
}

type Reply struct {
	Status int
	Body   string
}

type FakeServe struct {
	Work config.Work

	srv     *http.Server
	route   func(Seen) Reply
	mu      sync.Mutex
	reqs    []Seen
	context string
	probes  int
}

func NewFakeServe(t T, route func(Seen) Reply) *FakeServe {
	t.Helper()
	f := &FakeServe{route: route, context: FakeServeContext}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Errorf("fake bd serve: %v", err)
		return f
	}
	f.srv = &http.Server{Handler: http.HandlerFunc(f.handle), ReadHeaderTimeout: time.Minute}
	go func() { _ = f.srv.Serve(ln) }()
	t.Cleanup(f.Close)
	dir := t.TempDir()
	if err := config.EnsureWorkToken(dir); err != nil {
		t.Errorf("fake bd serve: %v", err)
	}
	f.Work = config.Work{Dir: dir, Host: "dolt.example", Port: 3307, ServeAddr: ln.Addr().String(), Timeout: "5s"}
	return f
}

func (f *FakeServe) handle(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	s := Seen{Method: r.Method, Path: strings.TrimPrefix(r.URL.Path, apiRoot), Query: r.URL.Query(), Body: string(data), Auth: r.Header.Get("Authorization")}
	var rep Reply
	if s.Path == "/context" {
		f.mu.Lock()
		f.probes++
		rep = Reply{Status: http.StatusOK, Body: f.context}
		f.mu.Unlock()
	} else {
		f.mu.Lock()
		f.reqs = append(f.reqs, s)
		f.mu.Unlock()
		rep = f.route(s)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(rep.Status)
	_, _ = w.Write([]byte(rep.Body))
}

func (f *FakeServe) Close() {
	if f.srv != nil {
		_ = f.srv.Shutdown(context.Background())
	}
}

func (f *FakeServe) Requests() []Seen {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Seen(nil), f.reqs...)
}

func (f *FakeServe) Probes() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.probes
}

func (f *FakeServe) SetContext(body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.context = body
}

// FakeRunner answers bd calls in process: the same replies and call records as Shim, with no process per call.
type FakeRunner struct {
	t          T
	dir        string
	mu         sync.Mutex
	def        Answer
	forSub     map[string]Answer
	when       []whenRule
	calls      []Call
	spans      []fakeSpan
	clock      int
	started    int
	rendezvous int
	wait       time.Duration
	cond       *sync.Cond
}

type whenRule struct {
	key string
	r   Answer
}

type Answer struct {
	Stdout string
	Stderr string
	Status int
}

type fakeSpan struct{ start, end int }

func NewFakeRunner(t T) *FakeRunner {
	t.Helper()
	f := &FakeRunner{t: t, dir: t.TempDir(), forSub: map[string]Answer{}}
	f.cond = sync.NewCond(&f.mu)
	return f
}

func (f *FakeRunner) Reply(stdout, stderr string, status int) {
	f.mu.Lock()
	f.def = Answer{Stdout: stdout, Stderr: stderr, Status: status}
	f.mu.Unlock()
}

func (f *FakeRunner) ReplyFor(subcommand, stdout, stderr string, status int) {
	f.mu.Lock()
	f.forSub[subcommand] = Answer{Stdout: stdout, Stderr: stderr, Status: status}
	f.mu.Unlock()
}

func (f *FakeRunner) ReplyWhen(args []string, stdout, stderr string, status int) {
	f.mu.Lock()
	f.when = append(f.when, whenRule{key: joinKey(args), r: Answer{Stdout: stdout, Stderr: stderr, Status: status}})
	f.mu.Unlock()
}

// Rendezvous makes each call wait until n calls have started, so a test can prove they ran side by side.
func (f *FakeRunner) Rendezvous(n int, timeout time.Duration) {
	f.mu.Lock()
	f.rendezvous, f.wait = n, timeout
	f.mu.Unlock()
}

func (f *FakeRunner) Run(ctx context.Context, actor string, args []string) ([]byte, error) {
	if err := checkActor(actor); err != nil {
		return nil, err
	}
	if err := deny(args); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.calls = append(f.calls, Call{Args: append([]string{"--actor", actor, "-C", f.dir}, args...), Env: map[string]string{}, Dir: f.dir})
	f.clock++
	span := len(f.spans)
	f.spans = append(f.spans, fakeSpan{start: f.clock})
	f.started++
	f.cond.Broadcast()
	if f.rendezvous > 0 {
		deadline := time.AfterFunc(f.wait, func() { f.mu.Lock(); f.cond.Broadcast(); f.mu.Unlock() })
		start := time.Now()
		for f.started < f.rendezvous && time.Since(start) < f.wait {
			f.cond.Wait()
		}
		deadline.Stop()
		if f.started < f.rendezvous {
			f.mu.Unlock()
			return nil, &ExitError{Status: shimRefusalStatus, Stderr: "the rendezvous timed out"}
		}
	}
	r := f.def
	if sub, ok := f.forSub[args[0]]; ok {
		r = sub
	}
	best := -1
	key := joinKey(args)
	for _, w := range f.when {
		if strings.HasPrefix(key, w.key) && len(w.key) >= best {
			best, r = len(w.key), w.r
		}
	}
	f.clock++
	f.spans[span].end = f.clock
	f.mu.Unlock()
	if r.Status != 0 {
		return nil, &ExitError{Status: r.Status, Stderr: strings.TrimSpace(r.Stderr)}
	}
	return []byte(r.Stdout), nil
}

func (f *FakeRunner) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Call(nil), f.calls...)
}

func (f *FakeRunner) MaxOverlap() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	most := 0
	for _, a := range f.spans {
		running := 0
		for _, b := range f.spans {
			if b.start <= a.start && b.end > a.start {
				running++
			}
		}
		most = max(most, running)
	}
	return most
}
