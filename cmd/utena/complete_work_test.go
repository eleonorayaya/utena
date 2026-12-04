package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
)

type workRequests struct {
	mu      sync.Mutex
	queries []string
	callers []string
}

func (r *workRequests) note(req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queries = append(r.queries, req.URL.RawQuery)
	r.callers = append(r.callers, req.Header.Get(api.CallerHeader))
}

func (r *workRequests) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.queries)
}

func workListing(rec *workRequests, list api.WorkListResponse) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/work" {
			http.NotFound(w, r)
			return
		}
		rec.note(r)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
	})
}

func workItem(id, title, typ string) api.WorkItem {
	return api.WorkItem{ID: id, Title: title, Type: typ, Status: "open", Projects: []string{"alpha"}, Tags: []string{}, After: []string{}}
}

func sampleWork() api.WorkListResponse {
	return api.WorkListResponse{
		Items:     []api.WorkItem{workItem("ut-1", "Piece one", "piece"), workItem("ut-1.1", "First task", "task"), workItem("ut-1.2", "Second task", "task")},
		WaitingOn: []api.WorkItem{workItem("ut-g1", "Legal review", "gate"), workItem("ut-1.1", "First task", "task")},
	}
}

const (
	pieceLine = "ut-1\tPiece one\n"
	task1Line = "ut-1.1\tFirst task\n"
	task2Line = "ut-1.2\tSecond task\n"
	gateLine  = "ut-g1\tLegal review\n"
)

func TestComplete_WorkIDs(t *testing.T) {
	t.Parallel()
	open := pieceLine + task1Line + task2Line
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"show", []string{"work", "show", ""}, open + gateLine + ":4\n"},
		{"show prefix", []string{"work", "show", "ut-1."}, task1Line + task2Line + ":4\n"},
		{"show gate prefix", []string{"work", "show", "ut-g"}, gateLine + ":4\n"},
		{"show second arg", []string{"work", "show", "ut-1", ""}, ":4\n"},
		{"close", []string{"work", "close", ""}, open + gateLine + ":4\n"},
		{"close second arg", []string{"work", "close", "ut-1.1", ""}, ":4\n"},
		{"note", []string{"work", "note", ""}, open + gateLine + ":4\n"},
		{"note text", []string{"work", "note", "ut-1.1", ""}, ":4\n"},
		{"wait offers tasks only", []string{"work", "wait", ""}, task1Line + task2Line + ":4\n"},
		{"wait text", []string{"work", "wait", "ut-1.1", ""}, ":4\n"},
		{"move offers pieces only", []string{"work", "move", ""}, pieceLine + ":4\n"},
		{"move second arg", []string{"work", "move", "ut-1", ""}, ":4\n"},
		{"tag", []string{"work", "tag", ""}, open + ":4\n"},
		{"tag tags", []string{"work", "tag", "ut-1.1", ""}, ":4\n"},
		{"edit", []string{"work", "edit", ""}, open + ":4\n"},
		{"edit after", []string{"work", "edit", "ut-1.1", "--after", ""}, open + ":4\n"},
		{"edit no-after", []string{"work", "edit", "ut-1.1", "--no-after", ""}, open + ":4\n"},
		{"edit second arg", []string{"work", "edit", "ut-1.1", ""}, ":4\n"},
		{"new parent", []string{"work", "new", "T", "--parent", ""}, open + ":4\n"},
		{"new after", []string{"work", "new", "T", "--parent", "ut-1", "--after", "ut-1.1"}, task1Line + ":4\n"},
		{"new project", []string{"work", "new", "T", "-p", ""}, ":4\n"},
		{"assign", []string{"work", "assign", ""}, open + ":4\n"},
		{"assign second arg", []string{"work", "assign", "ut-1.1", ""}, ":4\n"},
		{"take", []string{"work", "take", ""}, open + ":4\n"},
		{"take second arg", []string{"work", "take", "ut-1.1", ""}, ":4\n"},
		{"release", []string{"work", "release", ""}, open + ":4\n"},
		{"ls", []string{"work", "ls", ""}, ":4\n"},
		{"watch", []string{"work", "watch", ""}, ":4\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := fakeEnv(t, workListing(&workRequests{}, sampleWork()), nil)

			code, stdout, stderr := complete(t, env, wsRunner(), tt.args...)

			assert.Equal(t, 0, code)
			assert.Equal(t, tt.want, stdout)
			assert.Equal(t, directiveLine, stderr)
		})
	}
}

func TestComplete_WorkIDsAskForTheReadyListOnlyForTakeAndNeverForClosedItems(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args  []string
		query string
	}{
		"take":    {[]string{"work", "take", ""}, "ready=true"},
		"show":    {[]string{"work", "show", ""}, ""},
		"close":   {[]string{"work", "close", ""}, ""},
		"release": {[]string{"work", "release", ""}, ""},
		"edit":    {[]string{"work", "edit", "x", "--after", ""}, ""},
		"new":     {[]string{"work", "new", "T", "--parent", ""}, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := &workRequests{}
			env := fakeEnv(t, workListing(rec, sampleWork()), nil)

			complete(t, env, wsRunner(), tt.args...)

			assert.Equal(t, []string{tt.query}, rec.queries)
		})
	}
}

func TestComplete_WorkIDsAreAskedForOncePerTab(t *testing.T) {
	t.Parallel()
	rec := &workRequests{}
	env := fakeEnv(t, workListing(rec, sampleWork()), nil)

	complete(t, env, wsRunner(), "work", "close", "")

	assert.Equal(t, 1, rec.count())
}

func TestComplete_AGateInBothListsIsOfferedOnce(t *testing.T) {
	t.Parallel()
	list := sampleWork()
	list.Items = append(list.Items, workItem("ut-g1", "Legal review", "gate"))
	env := fakeEnv(t, workListing(&workRequests{}, list), nil)

	_, stdout, _ := complete(t, env, wsRunner(), "work", "close", "ut-g")

	assert.Equal(t, gateLine+":4\n", stdout)
}

func TestComplete_NoGateIsOfferedWhereTheCommandRefusesIt(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"wait", "move", "edit", "assign", "take", "tag", "release"} {
		t.Run(cmd, func(t *testing.T) {
			t.Parallel()
			env := fakeEnv(t, workListing(&workRequests{}, sampleWork()), nil)

			_, stdout, _ := complete(t, env, wsRunner(), "work", cmd, "ut-g")

			assert.Equal(t, ":4\n", stdout)
		})
	}
}

func TestComplete_ATabInATitleBecomesASpace(t *testing.T) {
	t.Parallel()
	list := api.WorkListResponse{Items: []api.WorkItem{workItem("ut-1.1", "a\tb", "task")}}
	env := fakeEnv(t, workListing(&workRequests{}, list), nil)

	_, stdout, _ := complete(t, env, wsRunner(), "work", "show", "")

	assert.Equal(t, "ut-1.1\ta b\n:4\n", stdout)
}

func TestComplete_TakeAsksAsTheCallingAgent(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args   []string
		env    map[string]string
		caller string
	}{
		"the variables":                {[]string{"work", "take", ""}, map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "impl"}, "ws.impl"},
		"the flags":                    {[]string{"work", "take", "-w", "other", "--as", "rev", ""}, nil, "other.rev"},
		"the flags beat the variables": {[]string{"work", "take", "-w", "other", "--as", "rev", ""}, map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "impl"}, "other.rev"},
		"no caller":                    {[]string{"work", "take", ""}, nil, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := &workRequests{}
			env := fakeEnv(t, workListing(rec, sampleWork()), tt.env)

			_, stdout, _ := complete(t, env, wsRunner(), tt.args...)

			assert.Equal(t, []string{tt.caller}, rec.callers)
			assert.Equal(t, pieceLine+task1Line+task2Line+":4\n", stdout)
		})
	}
}

func TestComplete_TakeOffersNothingForAHalfOrABadCaller(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		args []string
		env  map[string]string
	}{
		"one variable":   {[]string{"work", "take", ""}, map[string]string{"UTENA_WORKSPACE": "ws"}},
		"the other one":  {[]string{"work", "take", ""}, map[string]string{"UTENA_AGENT": "impl"}},
		"a bad variable": {[]string{"work", "take", ""}, map[string]string{"UTENA_WORKSPACE": "W S", "UTENA_AGENT": "impl"}},
		"half the flags": {[]string{"work", "take", "-w", "ws", ""}, nil},
		"a bad flag":     {[]string{"work", "take", "-w", "ws", "--as", "Bad", ""}, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := &workRequests{}
			env := fakeEnv(t, workListing(rec, sampleWork()), tt.env)

			code, stdout, stderr := complete(t, env, wsRunner(), tt.args...)

			assert.Equal(t, 0, code)
			assert.Equal(t, ":4\n", stdout)
			assert.Equal(t, directiveLine, stderr)
			assert.Zero(t, rec.count())
		})
	}
}

func TestComplete_EveryOtherWorkCommandSendsNoCallerAndOffersTheWholeOpenList(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"show", "release", "close", "assign"} {
		t.Run(cmd, func(t *testing.T) {
			t.Parallel()
			rec := &workRequests{}
			env := fakeEnv(t, workListing(rec, sampleWork()), map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "impl"})

			_, stdout, _ := complete(t, env, wsRunner(), "work", cmd, "ut-1.2")

			assert.Equal(t, []string{""}, rec.callers)
			assert.Equal(t, task2Line+":4\n", stdout)
		})
	}
}

func TestComplete_WorkIDFailuresOfferNothing(t *testing.T) {
	t.Parallel()
	status := func(code int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
	}
	garbage := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{not json"))
	})
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	noServer, err := writeConfig(t.TempDir(), `{}`)
	require.NoError(t, err)
	downConfig, err := writeConfig(t.TempDir(), `{"client":{"server":"http://127.0.0.1:1"}}`)
	require.NoError(t, err)
	tests := map[string]environment{
		"no client.server":              configEnv(noServer),
		"server down":                   configEnv(downConfig),
		"401":                           fakeEnv(t, status(401), nil),
		"500":                           fakeEnv(t, status(500), nil),
		"malformed JSON":                fakeEnv(t, garbage, nil),
		"slower than the probe timeout": fakeEnv(t, slow, map[string]string{"UTENA_PROBE_TIMEOUT": "1ms"}),
	}
	for name, env := range tests {
		for _, cmd := range []string{"show", "take"} {
			t.Run(name+" "+cmd, func(t *testing.T) {
				t.Parallel()

				code, stdout, stderr := complete(t, env, wsRunner(), "work", cmd, "")

				assert.Equal(t, 0, code)
				assert.Equal(t, ":4\n", stdout)
				assert.Equal(t, directiveLine, stderr)
			})
		}
	}
}

func TestResolveCaller_FollowsTheFlagsThenTheVariables(t *testing.T) {
	t.Parallel()
	both := map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "impl"}
	tests := map[string]struct {
		args    []string
		env     map[string]string
		want    caller
		wantErr string
	}{
		"nothing":                      {nil, nil, caller{}, ""},
		"the variables":                {nil, both, caller{ws: "ws", agent: "impl"}, ""},
		"the flags":                    {[]string{"-w", "a", "--as", "b"}, nil, caller{ws: "a", agent: "b"}, ""},
		"the flags beat the variables": {[]string{"-w", "a", "--as", "b"}, both, caller{ws: "a", agent: "b"}, ""},
		"an empty variable":            {nil, map[string]string{"UTENA_WORKSPACE": "", "UTENA_AGENT": ""}, caller{}, ""},
		"one variable":                 {nil, map[string]string{"UTENA_WORKSPACE": "ws"}, caller{}, "UTENA_WORKSPACE and UTENA_AGENT go together: set both or neither"},
		"the other variable":           {nil, map[string]string{"UTENA_AGENT": "impl"}, caller{}, "UTENA_WORKSPACE and UTENA_AGENT go together: set both or neither"},
		"one flag":                     {[]string{"-w", "a"}, both, caller{}, "-w and --as go together: give both or neither"},
		"the other flag":               {[]string{"--as", "b"}, nil, caller{}, "-w and --as go together: give both or neither"},
		"a bad workspace flag":         {[]string{"-w", "W S", "--as", "b"}, nil, caller{}, "-w \"W S\" must match"},
		"a bad agent flag":             {[]string{"-w", "a", "--as", "Bad"}, nil, caller{}, "--as \"Bad\" must match"},
		"a bad workspace variable":     {nil, map[string]string{"UTENA_WORKSPACE": "W S", "UTENA_AGENT": "impl"}, caller{}, "UTENA_WORKSPACE \"W S\" must match"},
		"a bad agent variable":         {nil, map[string]string{"UTENA_WORKSPACE": "ws", "UTENA_AGENT": "Bad"}, caller{}, "UTENA_AGENT \"Bad\" must match"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var c caller
			cmd := &cobra.Command{Use: "x"}
			addCaller(cmd, &c)
			require.NoError(t, cmd.ParseFlags(tt.args))
			env := withEnv(environment{lookup: func(string) (string, bool) { return "", false }}, tt.env)

			got, err := resolveCaller(cmd, env, c)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
