package bd_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/bd"
	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/testsupport"
)

type (
	seen  = bd.Seen
	reply = bd.Reply
)

func ok(body string) reply { return reply{200, body} }

const goodContext = bd.FakeServeContext

type fake struct {
	*bd.FakeServe
	t   *testing.T
	api *bd.API
}

func newFake(t *testing.T, route func(s seen) reply) *fake {
	t.Helper()
	f := &fake{FakeServe: bd.NewFakeServe(t, route), t: t}
	api, err := bd.NewAPI(f.Work, nil)
	require.NoError(t, err)
	f.api = api
	return f
}

func (f *fake) run(who string, args ...string) (string, error) {
	f.t.Helper()
	out, err := f.api.Run(context.Background(), who, args)
	return string(out), err
}

func one(t *testing.T, f *fake) seen {
	t.Helper()
	reqs := f.Requests()
	require.Len(t, reqs, 1)
	return reqs[0]
}

func always(body string) func(seen) reply { return func(seen) reply { return ok(body) } }

const itemList = `{"items":[{"id":"ut-1","title":"A","notes":"n","description":"d","design":"x","acceptance_criteria":"y"},{"id":"ut-2","title":"B"}],"has_more":false}`

func TestAPI_EachReadBecomesOneRequestAndTheCLIsJSON(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name   string
		args   []string
		path   string
		query  string
		answer string
		want   string
	}{
		{"open set", []string{"list", "--json", "--limit", "2000", "--include-gates", "--status", "open,in_progress,blocked,deferred,pinned,hooked", "--readonly"}, "/issues", "include_gates=true&limit=2000&status=open%2Cin_progress%2Cblocked%2Cdeferred%2Cpinned%2Chooked", itemList, `[{"id":"ut-1","title":"A","notes":"n","description":"d","design":"x","acceptance_criteria":"y"},{"id":"ut-2","title":"B"}]`},
		{"list by label and all", []string{"list", "--json", "--limit", "0", "-l", "project:demo", "--all", "-l", "x", "--readonly"}, "/issues", "label=project%3Ademo&label=x&limit=0&status=all", itemList, `[{"id":"ut-1","title":"A","notes":"n","description":"d","design":"x","acceptance_criteria":"y"},{"id":"ut-2","title":"B"}]`},
		{"list mine", []string{"list", "--json", "--limit", "100", "--assignee", "w.a", "-l", "project:demo", "--readonly"}, "/issues", "assignee=w.a&label=project%3Ademo&limit=100", itemList, `[{"id":"ut-1","title":"A","notes":"n","description":"d","design":"x","acceptance_criteria":"y"},{"id":"ut-2","title":"B"}]`},
		{"brief drops the long text fields", []string{"list", "-l", "project:demo", "--status", "in_progress", "--json", "--limit", "0", "--brief", "--readonly"}, "/issues", "label=project%3Ademo&limit=0&status=in_progress", itemList, `[{"id":"ut-1","title":"A"},{"id":"ut-2","title":"B"}]`},
		{"empty list is an empty array", []string{"list", "--json", "--limit", "5", "--readonly"}, "/issues", "limit=5", `{"items":null}`, `[]`},
		{"children include closed", []string{"children", "ut-9", "--json", "--readonly"}, "/issues", "limit=0&parent=ut-9&status=all", itemList, `[{"id":"ut-1","title":"A","notes":"n","description":"d","design":"x","acceptance_criteria":"y"},{"id":"ut-2","title":"B"}]`},
		{"ready", []string{"ready", "--parent", "ut-9", "-t", "task", "-l", "a", "--json", "--limit", "100", "--readonly"}, "/ready", "label=a&limit=100&parent=ut-9&type=task", itemList, `[{"id":"ut-1","title":"A","notes":"n","description":"d","design":"x","acceptance_criteria":"y"},{"id":"ut-2","title":"B"}]`},
		{"ready brief", []string{"ready", "-l", "project:demo", "-t", "task", "--json", "--limit", "0", "--brief", "--readonly"}, "/ready", "label=project%3Ademo&limit=0&type=task", itemList, `[{"id":"ut-1","title":"A"},{"id":"ut-2","title":"B"}]`},
		{"show one is wrapped", []string{"show", "ut-1", "--json", "--readonly"}, "/issues/ut-1", "", `{"id":"ut-1","title":"A"}`, `[{"id":"ut-1","title":"A"}]`},
		{"count by status", []string{"count", "-l", "project:demo", "-t", "task", "--by-status", "--json", "--readonly"}, "/issues:count", "group_by=status&label=project%3Ademo&type=task", `{"groups":{"open":2,"closed":1},"total":3}`, `{"groups":[{"count":1,"group":"closed"},{"count":2,"group":"open"}],"schema_version":1,"total":3}`},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			f := newFake(t, always(row.answer))

			out, err := f.run("owner", row.args...)

			require.NoError(t, err)
			req := one(t, f)
			assert.Equal(t, http.MethodGet, req.Method)
			assert.Equal(t, row.path, req.Path)
			assert.Equal(t, row.query, req.Query.Encode())
			assert.JSONEq(t, row.want, out)
		})
	}
}

func TestAPI_ShowOfSeveralIdsSkipsTheMissingAndAllMissingIsNotFound(t *testing.T) {
	t.Parallel()
	route := func(s seen) reply {
		if s.Path == "/issues/ut-2" {
			return reply{404, `{"code":"not_found","detail":"no issue or wisp with that id"}`}
		}
		return ok(`{"id":"` + strings.TrimPrefix(s.Path, "/issues/") + `"}`)
	}
	f := newFake(t, route)

	out, err := f.run("owner", "show", "ut-1", "ut-2", "ut-3", "--json", "--readonly")
	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":"ut-1"},{"id":"ut-3"}]`, out)

	_, err = f.run("owner", "show", "ut-2", "--json", "--readonly")
	var exitErr *bd.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 1, exitErr.Status)
	assert.Equal(t, "Issue ut-2 not found", exitErr.Stderr)

	_, err = f.run("owner", "show", "ut-2", "ut-2", "--json", "--readonly")
	require.ErrorAs(t, err, &exitErr)
	assert.Contains(t, exitErr.Stderr, "no issue found matching")
}

func TestAPI_EachWriteSendsTheActorAndTheRightBody(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name   string
		args   []string
		method string
		path   string
		body   string
		answer string
		out    string
	}{
		{"create an epic", []string{"create", "--title=Goal", "-t", "epic", "-l", "project:demo", "--silent"}, "POST", "/issues", `{"title":"Goal","issue_type":"epic","priority":2,"actor":"w.a","labels":["project:demo"],"metadata":{"creator":"w.a"}}`, `{"id":"ut-7"}`, "ut-7\n"},
		{"create a task", []string{"create", "--title=Task", "-t", "task", "--parent", "ut-7", "--deps", "ut-3,ut-4", "-l", "project:demo,x", "--silent"}, "POST", "/issues", `{"title":"Task","issue_type":"task","priority":2,"actor":"w.a","parent_id":"ut-7","labels":["project:demo","x"],"dependencies":[{"target_id":"ut-3","type":"blocks"},{"target_id":"ut-4","type":"blocks"}],"metadata":{"creator":"w.a"}}`, `{"id":"ut-7.1"}`, "ut-7.1\n"},
		{"note", []string{"note", "ut-1", "--", "-hello there"}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"append_notes":"-hello there"}}`, `{}`, ""},
		{"replace the notes", []string{"update", "ut-1", "--notes=a\nb"}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"notes":"a\nb"}}`, `{}`, ""},
		{"clear the notes", []string{"update", "ut-1", "--notes="}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"notes":""}}`, `{}`, ""},
		{"label add", []string{"label", "add", "ut-1", "a,b"}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"add_labels":["a","b"]}}`, `{}`, ""},
		{"label remove", []string{"label", "remove", "ut-1", "a"}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"remove_labels":["a"]}}`, `{}`, ""},
		{"retitle", []string{"update", "ut-1", "--title=New"}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"title":"New"}}`, `{}`, ""},
		{"record metadata", []string{"update", "ut-1", "--metadata", `{"reply":{"answer":"yes","by":"w.a"}}`}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"metadata":{"merge":{"reply":{"answer":"yes","by":"w.a"}}}}}`, `{}`, ""},
		{"set the holder", []string{"update", "ut-1", "--assignee", "w.a"}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"assignee":"w.a"}}`, `{}`, ""},
		{"clear the holder", []string{"update", "ut-1", "--assignee", ""}, "PATCH", "/issues/ut-1", `{"actor":"w.a","patch":{"assignee":""}}`, `{}`, ""},
		{"claim", []string{"update", "ut-1", "--claim"}, "POST", "/issues/ut-1:claim", `{"actor":"w.a"}`, `{}`, ""},
		{"unclaim", []string{"unclaim", "ut-1"}, "POST", "/issues/ut-1:release", `{"actor":"w.a"}`, `{}`, ""},
		{"dep add", []string{"dep", "add", "ut-1", "ut-2"}, "POST", "/dependencies:add", `{"actor":"w.a","edges":[{"issue_id":"ut-1","depends_on_id":"ut-2","type":"blocks"}]}`, `{}`, ""},
		{"dep rm", []string{"dep", "rm", "ut-1", "ut-2"}, "POST", "/dependencies:remove", `{"actor":"w.a","issue_id":"ut-1","depends_on_id":"ut-2"}`, `{}`, ""},
		{"close with force and reason", []string{"close", "ut-1", "--force", "--reason=done it"}, "POST", "/issues/ut-1:close", `{"actor":"w.a","force":true,"reason":"done it"}`, `{}`, ""},
		{"close plain", []string{"close", "ut-1"}, "POST", "/issues/ut-1:close", `{"actor":"w.a"}`, `{}`, ""},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			f := newFake(t, always(row.answer))

			out, err := f.run("w.a", row.args...)

			require.NoError(t, err)
			assert.Equal(t, row.out, out)
			req := one(t, f)
			assert.Equal(t, row.method, req.Method)
			assert.Equal(t, row.path, req.Path)
			assert.JSONEq(t, row.body, req.Body)
		})
	}
}

func TestAPI_AGateIsOneBatchWithTheLinkAndCreatorInMetadataAndAnswersTheGateItem(t *testing.T) {
	t.Parallel()
	route := func(s seen) reply {
		if s.Method == http.MethodPost {
			return ok(`{"items":[{"kind":"create","issue_id":"ut-g1"},{"kind":"dep_add"}],"keys":{"g":"ut-g1"}}`)
		}
		return ok(`{"id":"ut-g1","issue_type":"gate","metadata":{"await_id":"LINK"}}`)
	}
	f := newFake(t, route)

	out, err := f.run("w.a", "gate", "create", "--type", "human", "--blocks", "ut-5", "--title=wait for it", "--await-id=LINK", "--json")

	require.NoError(t, err)
	assert.JSONEq(t, `{"id":"ut-g1","issue_type":"gate","metadata":{"await_id":"LINK"}}`, out)
	reqs := f.Requests()
	require.Len(t, reqs, 2)
	assert.Equal(t, "/issues:batchApply", reqs[0].Path)
	assert.JSONEq(t, `{"actor":"w.a","items":[
		{"kind":"create","create":{"key":"g","title":"wait for it","issue_type":"gate","priority":2,"metadata":{"await_type":"human","await_id":"LINK","creator":"w.a"}}},
		{"kind":"dep_add","dep_add":{"source":{"id":"ut-5"},"target":{"key":"g"},"type":"blocks"}}]}`, reqs[0].Body)
	assert.Equal(t, "/issues/ut-g1", reqs[1].Path)
}

func TestAPI_ErrorsKeepTheStatusClassesTheCallersReadFromTheCLI(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name   string
		status int
		body   string
		args   []string
		check  func(t *testing.T, err error)
	}{
		{"missing item", 404, `{"code":"not_found","detail":"no issue or wisp with that id"}`, []string{"update", "ut-1", "--claim"}, func(t *testing.T, err error) {
			var e *bd.ExitError
			require.ErrorAs(t, err, &e)
			assert.Equal(t, 1, e.Status)
			assert.Equal(t, "Issue ut-1 not found", e.Stderr)
		}},
		{"claimed by another", 409, `{"code":"already_claimed","detail":"issue already claimed by x"}`, []string{"update", "ut-1", "--claim"}, func(t *testing.T, err error) {
			var e *bd.ExitError
			require.ErrorAs(t, err, &e)
			assert.Equal(t, 1, e.Status)
			assert.Equal(t, "issue already claimed by x", e.Stderr)
		}},
		{"close refused", 409, `{"code":"not_closable","detail":"issue has open children; close them first or close with force"}`, []string{"close", "ut-1"}, func(t *testing.T, err error) {
			var e *bd.ExitError
			require.ErrorAs(t, err, &e)
			assert.Equal(t, "issue has open children; close them first or close with force", e.Stderr)
		}},
		{"dependency on nothing", 400, `{"code":"invalid_argument","detail":"edge 0 names no issue"}`, []string{"dep", "add", "ut-1", "ut-9"}, func(t *testing.T, err error) {
			var e *bd.ExitError
			require.ErrorAs(t, err, &e)
			assert.Contains(t, e.Stderr, "no issue found")
		}},
		{"dolt down", 503, `{"code":"db_unavailable","detail":"database temporarily unavailable; retry"}`, []string{"show", "ut-1"}, func(t *testing.T, err error) {
			var down *bd.ServerDownError
			require.ErrorAs(t, err, &down)
			assert.Equal(t, "the work database server is not reachable at dolt.example:3307", down.Error())
			assert.ErrorIs(t, err, bd.ErrServerDown)
		}},
		{"busy", 429, `{}`, []string{"show", "ut-1"}, func(t *testing.T, err error) { assertUnavailable(t, err, "busy") }},
		{"not ready", 503, `{"code":"other"}`, []string{"show", "ut-1"}, func(t *testing.T, err error) { assertUnavailable(t, err, "busy or not ready") }},
		{"server error", 500, `{"detail":"boom"}`, []string{"show", "ut-1"}, func(t *testing.T, err error) { assertUnavailable(t, err, "boom") }},
		{"wrong token", 401, `{"code":"unauthenticated","detail":"missing or invalid bearer token"}`, []string{"show", "ut-1"}, func(t *testing.T, err error) { assertUnavailable(t, err, "refused the token") }},
		{"unknown route is never not found", 404, `{"code":"not_found","detail":"no such route on this server"}`, []string{"show", "ut-1"}, func(t *testing.T, err error) {
			assertUnavailable(t, err, "does not know this route")
			var e *bd.ExitError
			assert.False(t, errors.As(err, &e))
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			f := newFake(t, func(seen) reply { return reply{row.status, row.body} })

			_, err := f.run("owner", row.args...)

			require.Error(t, err)
			row.check(t, err)
		})
	}
}

func assertUnavailable(t *testing.T, err error, text string) {
	t.Helper()
	var app *apperror.Error
	require.ErrorAs(t, err, &app)
	assert.Equal(t, apperror.Unavailable, app.Category)
	assert.Contains(t, app.Message, "bd serve at 127.0.0.1:")
	assert.Contains(t, app.Message, text)
}

func TestAPI_ASidecarThatIsDownOrATokenThatIsMissingIsUnavailableAndNamesTheSidecar(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{}`))
	f.Close()

	_, err := f.run("owner", "show", "ut-1")
	assertUnavailable(t, err, "is not reachable: is the sidecar running?")

	g := newFake(t, always(`{}`))
	require.NoError(t, os.Remove(config.WorkTokenPath(g.Work.Dir)))
	_, err = g.run("owner", "show", "ut-1")
	assertUnavailable(t, err, "is not ready")
	assert.Empty(t, g.Requests(), "no request goes out with no token")
	assert.Zero(t, g.Probes())

	require.NoError(t, os.WriteFile(config.WorkTokenPath(g.Work.Dir), []byte("short\n"), 0o600))
	_, err = g.run("owner", "show", "ut-1")
	assertUnavailable(t, err, "too short")
	assert.ErrorContains(t, err, config.WorkTokenPath(g.Work.Dir), "the cause keeps the path for the log")
	assert.Empty(t, g.Requests())
}

func TestAPI_TheTokenIsReadOnEveryRequestSoAReplacedFileChangesTheNextCall(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{"id":"ut-1"}`))
	first, err := config.ReadWorkToken(f.Work.Dir)
	require.NoError(t, err)

	_, err = f.run("owner", "show", "ut-1")
	require.NoError(t, err)
	next := strings.Repeat("ab", 20)
	require.NoError(t, os.WriteFile(config.WorkTokenPath(f.Work.Dir), []byte(next+"\n"), 0o600))
	_, err = f.run("owner", "show", "ut-1")
	require.NoError(t, err)

	reqs := f.Requests()
	require.Len(t, reqs, 2)
	assert.Equal(t, "Bearer "+first, reqs[0].Auth)
	assert.Equal(t, "Bearer "+next, reqs[1].Auth)
}

func TestAPI_TheContextIsCheckedOnceAndAgainAfterAFailure(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{"id":"ut-1"}`))
	f.SetContext(`{"api_version":"v0","database":"ut","capabilities":["issues.get"]}`)

	_, err := f.run("owner", "show", "ut-1")
	assertUnavailable(t, err, "lacks")
	assert.Contains(t, err.Error(), "issues.claim")
	assert.Empty(t, f.Requests())

	f.SetContext(goodContext)
	_, err = f.run("owner", "show", "ut-1")
	require.NoError(t, err)
	_, err = f.run("owner", "show", "ut-1")
	require.NoError(t, err)
	assert.Equal(t, 2, f.Probes(), "one failed check and one that passed; none after")
}

func TestAPI_AWrongVersionOrDatabaseFailsEveryCall(t *testing.T) {
	t.Parallel()
	for name, ctx := range map[string]string{
		"version":  `{"api_version":"v1","database":"ut","capabilities":[]}`,
		"database": `{"api_version":"v0","database":"other","capabilities":[]}`,
		"garbage":  `nope`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFake(t, always(`{}`))
			f.SetContext(ctx)
			_, err := f.run("owner", "show", "ut-1")
			assertUnavailable(t, err, "")
			assert.Empty(t, f.Requests())
		})
	}
}

func TestAPI_NoMoreThanTwelveRequestsAreInFlightAndAllOfThemAnswer(t *testing.T) {
	t.Parallel()
	var inflight, peak atomic.Int32
	release := make(chan struct{})
	route := func(s seen) reply {
		n := inflight.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		<-release
		inflight.Add(-1)
		return ok(`{"id":"ut-1"}`)
	}
	f := newFake(t, route)
	var wg sync.WaitGroup
	errs := make(chan error, 30)
	for range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.api.Run(context.Background(), "owner", []string{"show", "ut-1"})
			errs <- err
		}()
	}
	require.Eventually(t, func() bool { return inflight.Load() == 12 }, 5*time.Second, 5*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	assert.EqualValues(t, 12, inflight.Load())
	close(release)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	assert.EqualValues(t, 12, peak.Load())
}

func TestAPI_ACallWaitingForASlotGivesUpWithItsContext(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	f := newFake(t, func(seen) reply { <-release; return ok(`{}`) })
	defer close(release)
	for range 12 {
		go func() { _, _ = f.api.Run(context.Background(), "owner", []string{"show", "ut-1"}) }()
	}
	require.Eventually(t, func() bool { return len(f.Requests()) == 12 }, 5*time.Second, 5*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := f.api.Run(ctx, "owner", []string{"show", "ut-1"})

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestAPI_AWriteThatFailsIsNotRetried(t *testing.T) {
	t.Parallel()
	f := newFake(t, func(seen) reply { return reply{500, `{"detail":"boom"}`} })

	_, err := f.run("owner", "create", "--title=x", "-t", "epic", "--silent")

	require.Error(t, err)
	assert.Len(t, f.Requests(), 1)
}

func TestAPI_AnArgumentListItDoesNotKnowIsRefusedBeforeAnyRequest(t *testing.T) {
	t.Parallel()
	f := newFake(t, always(`{}`))
	for _, args := range [][]string{
		{"list", "--sort", "x"},
		{"list", "--limit"},
		{"show"},
		{"dep", "sideways", "a", "b"},
		{"label", "add", "ut-1"},
		{"update", "ut-1"},
		{"update", "ut-1", "--claim", "--title=x"},
		{"update", "ut-1", "--assignee", "w.a", "--title=x"},
		{"update", "ut-1", "--metadata", `{"a":1}`, "--title=x"},
		{"update", "ut-1", "--metadata", "not json"},
		{"update", "ut-1", "--metadata", "[1]"},
		{"update", "ut-1", "--metadata", "null"},
		{"gate", "list"},
		{"count", "-l", "x", "--json"},
		{"close", "ut-1", "ut-2"},
		{"sql", "select 1"},
		{"init"},
		{"close", "ut-1", "--db", "x"},
		{"epic", "close-eligible"},
		{"mystery"},
		{},
	} {
		_, err := f.run("owner", args...)
		require.Error(t, err, args)
		assert.ErrorIs(t, err, bd.ErrDenied, args)
	}
	_, err := f.run("-x", "list")
	assert.ErrorIs(t, err, bd.ErrBadActor)
	assert.Empty(t, f.Requests())
}

func TestAPI_ReadyAnswersTheProbeWithTheTokenAndNoSlot(t *testing.T) {
	t.Parallel()
	f := newFake(t, func(s seen) reply {
		assert.Equal(t, "/ready", s.Path)
		assert.Equal(t, "1", s.Query.Get("limit"))
		assert.NotEmpty(t, s.Auth)
		return ok(`{"items":[]}`)
	})
	require.NoError(t, f.api.Ready(context.Background()))
	assert.Zero(t, f.Probes(), "the probe does not check the context")

	down := newFake(t, func(seen) reply { return reply{503, `{"code":"db_unavailable"}`} })
	var server *bd.ServerDownError
	require.ErrorAs(t, down.api.Ready(context.Background()), &server)

	gone := newFake(t, always(`{}`))
	gone.Close()
	assertUnavailable(t, gone.api.Ready(context.Background()), "not reachable")
}

func TestNewAPI_NeedsALoopbackServeAddressAndAWorkDirectory(t *testing.T) {
	t.Parallel()
	_, err := bd.NewAPI(config.Work{Dir: t.TempDir()}, nil)
	assert.ErrorIs(t, err, bd.ErrNotConfigured)
	assert.Contains(t, err.Error(), "work.serve_addr")
	_, err = bd.NewAPI(config.Work{Dir: t.TempDir(), ServeAddr: "10.0.0.1:80"}, nil)
	assert.ErrorIs(t, err, bd.ErrNotConfigured)
	_, err = bd.NewAPI(config.Work{ServeAddr: "127.0.0.1:80"}, nil)
	assert.ErrorIs(t, err, bd.ErrNotConfigured)
}

func TestAPI_ASilentSidecarTimesOutWithTheCallersContext(t *testing.T) {
	t.Parallel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	dir := t.TempDir()
	require.NoError(t, config.EnsureWorkToken(dir))
	api, err := bd.NewAPI(config.Work{Dir: dir, ServeAddr: l.Addr().String(), Timeout: "5s"}, nil)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err = api.Run(ctx, "owner", []string{"show", "ut-1"})

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestAPI_ReadyAnswersWhileEveryRequestSlotIsTaken(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	f := newFake(t, func(s seen) reply {
		if s.Path == "/ready" {
			return ok(`{"items":[]}`)
		}
		<-release
		return ok(`{}`)
	})
	defer close(release)
	for range 12 {
		go func() { _, _ = f.api.Run(context.Background(), "owner", []string{"show", "ut-1"}) }()
	}
	require.Eventually(t, func() bool { return len(f.Requests()) == 12 }, 5*time.Second, 5*time.Millisecond)

	done := make(chan error, 1)
	go func() { done <- f.api.Ready(context.Background()) }()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("the readiness probe waited for a slot")
	}
}

func TestAPI_ReadyGivesUpWithinTheBoundOnASidecarThatNeverAnswers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, config.EnsureWorkToken(dir))
	api, err := bd.NewAPI(config.Work{Dir: dir, Host: "dolt.example", Port: 3307, ServeAddr: testsupport.HangingListener(t), Timeout: "60s"}, nil)
	require.NoError(t, err)

	start := time.Now()
	err = api.Ready(context.Background())

	assertUnavailable(t, err, "did not answer in time")
	assert.Less(t, time.Since(start), 4*time.Second)
}

func TestAPI_TheContextIsCheckedAgainAfterAWorkCallThatWasUnavailable(t *testing.T) {
	t.Parallel()
	fail := atomic.Bool{}
	f := newFake(t, func(seen) reply {
		if fail.Load() {
			return reply{500, `{"detail":"boom"}`}
		}
		return ok(`{"id":"ut-1"}`)
	})

	_, err := f.run("owner", "show", "ut-1")
	require.NoError(t, err)
	_, err = f.run("owner", "show", "ut-1")
	require.NoError(t, err)
	assert.Equal(t, 1, f.Probes())

	fail.Store(true)
	_, err = f.run("owner", "show", "ut-1")
	require.Error(t, err)
	fail.Store(false)
	_, err = f.run("owner", "show", "ut-1")
	require.NoError(t, err)
	assert.Equal(t, 2, f.Probes(), "checked again after the failed call")

	f.SetContext(`{"api_version":"v0","database":"ut","capabilities":[]}`)
	fail.Store(true)
	_, _ = f.run("owner", "show", "ut-1")
	fail.Store(false)
	_, err = f.run("owner", "show", "ut-1")
	assertUnavailable(t, err, "lacks")
}
