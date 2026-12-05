package bd_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/bd"
)

var claimTake = []string{"ready", "--parent", "ut-9", "-t", "task", "-l", "x", "--claim", "--json", "--limit", "1"}

func readyOf(ids ...string) string {
	items := make([]string, len(ids))
	for i, id := range ids {
		items[i] = fmt.Sprintf(`{"id":%q}`, id)
	}
	return `{"items":[` + strings.Join(items, ",") + `]}`
}

func claimsOf(f *fake) []string {
	var ids []string
	for _, r := range f.Requests() {
		if r.Method == http.MethodPost && strings.HasSuffix(r.Path, ":claim") {
			ids = append(ids, strings.TrimSuffix(strings.TrimPrefix(r.Path, "/issues/"), ":claim"))
		}
	}
	return ids
}

func TestAPI_TheScopedClaimListsReadyTasksOfThePieceAndClaimsTheFirstOne(t *testing.T) {
	t.Parallel()
	f := newFake(t, func(s seen) reply {
		switch {
		case s.Path == "/ready":
			return ok(readyOf("ut-9.1", "ut-9.2"))
		case strings.HasSuffix(s.Path, ":claim"):
			return ok(`{"already_claimed":false,"issue":{"id":"ut-9.1"}}`)
		}
		return ok(`{"id":"ut-9.1","title":"full","labels":["x"]}`)
	})

	out, err := f.run("w.a", claimTake...)

	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":"ut-9.1","title":"full","labels":["x"]}]`, out)
	reqs := f.Requests()
	require.Len(t, reqs, 3)
	assert.Equal(t, "label=x&limit=5&parent=ut-9&type=task", reqs[0].Query.Encode())
	assert.Equal(t, "/issues/ut-9.1:claim", reqs[1].Path)
	assert.JSONEq(t, `{"actor":"w.a"}`, reqs[1].Body)
	assert.Equal(t, "/issues/ut-9.1", reqs[2].Path)
}

func TestAPI_ALostRaceOnTheFirstCandidateClaimsTheNextOne(t *testing.T) {
	t.Parallel()
	f := newFake(t, func(s seen) reply {
		switch {
		case s.Path == "/ready":
			return ok(readyOf("ut-9.1", "ut-9.2", "ut-9.3"))
		case s.Path == "/issues/ut-9.1:claim":
			return reply{409, `{"code":"already_claimed","detail":"issue already claimed by w.b"}`}
		case strings.HasSuffix(s.Path, ":claim"):
			return ok(`{"already_claimed":false,"issue":{"id":"ut-9.2"}}`)
		}
		return ok(`{"id":"ut-9.2","title":"full"}`)
	})

	out, err := f.run("w.a", claimTake...)

	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":"ut-9.2","title":"full"}]`, out)
	assert.Equal(t, []string{"ut-9.1", "ut-9.2"}, claimsOf(f))
}

func TestAPI_TheClaimListIsReadAgainWhenEveryCandidateWasTakenAndTheRetriesAreBounded(t *testing.T) {
	t.Parallel()
	var lists atomic.Int32
	f := newFake(t, func(s seen) reply {
		switch {
		case s.Path == "/ready":
			if lists.Add(1) == 2 {
				return ok(readyOf("ut-9.8"))
			}
			return ok(readyOf("ut-9.1", "ut-9.2"))
		case s.Path == "/issues/ut-9.8:claim":
			return ok(`{}`)
		case strings.HasSuffix(s.Path, ":claim"):
			return reply{409, `{"code":"already_claimed","detail":"taken"}`}
		}
		return ok(`{"id":"ut-9.8"}`)
	})

	out, err := f.run("w.a", claimTake...)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":"ut-9.8"}]`, out)
	assert.Equal(t, []string{"ut-9.1", "ut-9.2", "ut-9.8"}, claimsOf(f))

	always409 := newFake(t, func(s seen) reply {
		if s.Path == "/ready" {
			return ok(readyOf("ut-9.1", "ut-9.2", "ut-9.3", "ut-9.4", "ut-9.5"))
		}
		return reply{409, `{"code":"already_claimed","detail":"taken"}`}
	})
	_, err = always409.run("w.a", claimTake...)
	var exitErr *bd.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 1, exitErr.Status)
	assert.Contains(t, exitErr.Stderr, "claimed by someone else")
	assert.Len(t, claimsOf(always409), 15, "three rounds of five, then it stops")
}

func TestAPI_NothingReadyClaimsNothingAndAFailedClaimStopsTheLoop(t *testing.T) {
	t.Parallel()
	none := newFake(t, always(`{"items":[]}`))
	out, err := none.run("w.a", claimTake...)
	require.NoError(t, err)
	assert.Equal(t, "[]", out)
	assert.Empty(t, claimsOf(none))

	broken := newFake(t, func(s seen) reply {
		if s.Path == "/ready" {
			return ok(readyOf("ut-9.1", "ut-9.2"))
		}
		return reply{500, `{"detail":"boom"}`}
	})
	_, err = broken.run("w.a", claimTake...)
	assertUnavailable(t, err, "boom")
	assert.Equal(t, []string{"ut-9.1"}, claimsOf(broken))
}

func TestAPI_OnlyAClaimAnotherActorWonOrAGoneTaskSkipsToTheNextCandidate(t *testing.T) {
	t.Parallel()
	refusal := func(status int, body string) *fake {
		return newFake(t, func(s seen) reply {
			switch {
			case s.Path == "/ready":
				return ok(readyOf("ut-9.1", "ut-9.2"))
			case s.Path == "/issues/ut-9.1:claim":
				return reply{status, body}
			case strings.HasSuffix(s.Path, ":claim"):
				return ok(`{}`)
			}
			return ok(`{"id":"ut-9.2"}`)
		})
	}

	gone := refusal(404, `{"code":"not_found","detail":"no issue or wisp with that id"}`)
	out, err := gone.run("w.a", claimTake...)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":"ut-9.2"}]`, out)
	assert.Equal(t, []string{"ut-9.1", "ut-9.2"}, claimsOf(gone))

	for name, rep := range map[string]reply{
		"a bad request":    {400, `{"code":"invalid_argument","detail":"actor is wrong"}`},
		"another conflict": {409, `{"code":"not_claimable","detail":"issue is closed"}`},
		"a forbidden call": {403, `{"code":"forbidden","detail":"no"}`},
	} {
		t.Run(name, func(t *testing.T) {
			f := refusal(rep.Status, rep.Body)

			_, err := f.run("w.a", claimTake...)

			var exitErr *bd.ExitError
			require.ErrorAs(t, err, &exitErr)
			assert.NotContains(t, exitErr.Stderr, "claimed by someone else")
			assert.Equal(t, []string{"ut-9.1"}, claimsOf(f), "the loop stops at the first error that is not a lost race")
		})
	}
}

func TestAPI_AClaimThatWorkedButWhoseItemCannotBeReadIsAnErrorAndTheTaskStaysClaimed(t *testing.T) {
	t.Parallel()
	f := newFake(t, func(s seen) reply {
		switch {
		case s.Path == "/ready":
			return ok(readyOf("ut-9.1"))
		case strings.HasSuffix(s.Path, ":claim"):
			return ok(`{}`)
		}
		return reply{500, `{"detail":"boom"}`}
	})

	_, err := f.run("w.a", claimTake...)

	assertUnavailable(t, err, "boom")
	assert.Equal(t, []string{"ut-9.1"}, claimsOf(f))
}

type blockingState struct {
	parent    string
	blockedBy []string
}

func blockedRoute(items string, state map[string]blockingState, chunks *[]int) func(seen) reply {
	return func(s seen) reply {
		switch s.Path {
		case "/issues":
			return ok(items)
		case "/dependencies/blocking":
			ids := s.Query["issue_id"]
			*chunks = append(*chunks, len(ids))
			var parts []string
			for _, id := range ids {
				st := state[id]
				by, _ := jsonList(st.blockedBy)
				parts = append(parts, fmt.Sprintf(`{"id":%q,"blocked_by":%s,"blocks":[],"parent":%q}`, id, by, st.parent))
			}
			return ok(`{"items":[` + strings.Join(parts, ",") + `]}`)
		}
		return reply{404, `{}`}
	}
}

func jsonList(ids []string) (string, error) {
	if len(ids) == 0 {
		return "[]", nil
	}
	return `["` + strings.Join(ids, `","`) + `"]`, nil
}

func TestAPI_BlockedIsAnOpenBlockerOrABlockedParentAtAnyDepth(t *testing.T) {
	t.Parallel()
	items := `{"items":[
		{"id":"t1","issue_type":"task"},{"id":"t2","issue_type":"task"},{"id":"t3","issue_type":"task"},
		{"id":"t4","issue_type":"task"},{"id":"t5","issue_type":"task"}]}`
	state := map[string]blockingState{
		"t1":  {parent: "p1", blockedBy: []string{"g1"}},
		"t2":  {parent: "p1"},
		"t3":  {parent: "p2"},
		"t4":  {parent: "p3"},
		"t5":  {},
		"p1":  {parent: "top"},
		"p2":  {parent: "top", blockedBy: []string{"t9"}},
		"p3":  {parent: "mid"},
		"mid": {parent: "top"},
		"top": {},
	}
	var chunks []int
	f := newFake(t, blockedRoute(items, state, &chunks))

	out, err := f.run("owner", "blocked", "-l", "project:demo", "--json", "--readonly")

	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":"t1","issue_type":"task"},{"id":"t3","issue_type":"task"}]`, out)
	list := f.Requests()[0]
	assert.Equal(t, "label=project%3Ademo&limit=0&status=open%2Cin_progress%2Cblocked", list.Query.Encode())
}

func TestAPI_ABlockedParentFarUpTheTreeBlocksItsDescendantsAndCyclesEnd(t *testing.T) {
	t.Parallel()
	items := `{"items":[{"id":"t1"},{"id":"loop"}]}`
	state := map[string]blockingState{
		"t1":    {parent: "a"},
		"a":     {parent: "b"},
		"b":     {parent: "c", blockedBy: []string{"x"}},
		"c":     {},
		"loop":  {parent: "loop2"},
		"loop2": {parent: "loop"},
	}
	var chunks []int
	f := newFake(t, blockedRoute(items, state, &chunks))

	out, err := f.run("owner", "blocked", "--json")

	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":"t1"}]`, out)
}

func TestAPI_BlockedAsksForTheBlockersInBoundedChunks(t *testing.T) {
	t.Parallel()
	var sb strings.Builder
	sb.WriteString(`{"items":[`)
	state := map[string]blockingState{}
	for i := range 100 {
		if i > 0 {
			sb.WriteString(",")
		}
		id := fmt.Sprintf("t%d", i)
		fmt.Fprintf(&sb, `{"id":%q}`, id)
		state[id] = blockingState{}
	}
	sb.WriteString(`]}`)
	var chunks []int
	f := newFake(t, blockedRoute(sb.String(), state, &chunks))

	out, err := f.run("owner", "blocked", "--json")

	require.NoError(t, err)
	assert.Equal(t, "[]", out)
	assert.Equal(t, []int{40, 40, 20}, chunks)
}
