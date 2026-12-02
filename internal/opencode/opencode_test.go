package opencode_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/opencode"
)

func ev(typ, props string) opencode.Event {
	return opencode.Event{Type: typ, Properties: []byte(props)}
}

func TestTracker_StateComesFromTheRootSessionOnly(t *testing.T) {
	t.Parallel()

	snap := opencode.Snapshot{
		Sessions: []opencode.Session{{ID: "root"}, {ID: "kid", ParentID: "root"}},
		Status: map[string]struct {
			Type string `json:"type"`
		}{"kid": {Type: "busy"}},
	}
	tr := opencode.NewTracker(snap)

	assert.Equal(t, "idle", tr.State().State)
	_, ok := tr.Apply(ev("session.status", `{"sessionID":"kid","status":{"type":"busy"}}`))
	assert.False(t, ok)
	_, ok = tr.Apply(ev("message.part.updated", `{"part":{"sessionID":"kid"}}`))
	assert.False(t, ok)
	u, ok := tr.Apply(ev("session.status", `{"sessionID":"root","status":{"type":"busy"}}`))
	require.True(t, ok)
	assert.Equal(t, opencode.Update{State: "working", Progress: true}, u)
}

func TestTracker_ASessionCreatedWithAParentIsAChildFromThen(t *testing.T) {
	t.Parallel()

	tr := opencode.NewTracker(opencode.Snapshot{})
	_, _ = tr.Apply(ev("session.created", `{"info":{"id":"new","parentID":"root"}}`))

	_, ok := tr.Apply(ev("session.idle", `{"sessionID":"new"}`))
	assert.False(t, ok)
	_, ok = tr.Apply(ev("message.updated", `{"info":{"id":"m1","sessionID":"new"}}`))
	assert.False(t, ok)
	_, ok = tr.Apply(ev("message.updated", `{"info":{"id":"m1","sessionID":"root"}}`))
	assert.True(t, ok)
}

func TestTracker_AsksBlockAndRepliesReturnToWorking(t *testing.T) {
	t.Parallel()

	tr := opencode.NewTracker(opencode.Snapshot{})
	_, _ = tr.Apply(ev("session.status", `{"sessionID":"root","status":{"type":"busy"}}`))

	u, _ := tr.Apply(ev("permission.asked", `{"id":"p1","sessionID":"root","permission":"bash","patterns":["git","status"]}`))
	assert.Equal(t, opencode.Update{State: "blocked", Kind: "permission", Msg: "bash git status", Progress: true}, u)
	u, _ = tr.Apply(ev("permission.replied", `{"sessionID":"root","requestID":"p1","reply":"once"}`))
	assert.Equal(t, "working", u.State)

	u, _ = tr.Apply(ev("question.asked", `{"id":"q1","sessionID":"root","questions":[{"header":"Pick"}]}`))
	assert.Equal(t, opencode.Update{State: "blocked", Kind: "question", Msg: "Pick", Progress: true}, u)
	u, _ = tr.Apply(ev("question.rejected", `{"sessionID":"root","requestID":"q1"}`))
	assert.Equal(t, "working", u.State)

	_, _ = tr.Apply(ev("question.asked", `{"id":"q2","sessionID":"root","questions":[{"header":"Again"}]}`))
	u, _ = tr.Apply(ev("question.replied", `{"sessionID":"root","requestID":"q2","answers":[]}`))
	assert.Equal(t, "working", u.State)
}

func TestTracker_IdleAfterBusyAndOnlyProgressWhenTheStateRepeats(t *testing.T) {
	t.Parallel()

	tr := opencode.NewTracker(opencode.Snapshot{})
	_, _ = tr.Apply(ev("session.status", `{"sessionID":"root","status":{"type":"busy"}}`))

	u, ok := tr.Apply(ev("session.status", `{"sessionID":"root","status":{"type":"idle"}}`))
	require.True(t, ok)
	assert.Equal(t, "idle", u.State)
	u, ok = tr.Apply(ev("session.idle", `{"sessionID":"root"}`))
	require.True(t, ok)
	assert.Equal(t, opencode.Update{Progress: true}, u)
}

func TestTracker_HeartbeatsAndConnectedAreNotProgress(t *testing.T) {
	t.Parallel()

	tr := opencode.NewTracker(opencode.Snapshot{})
	for _, typ := range []string{"server.heartbeat", "server.connected"} {
		_, ok := tr.Apply(ev(typ, `{}`))
		assert.False(t, ok, typ)
	}
	_, ok := tr.Apply(ev("tui.toast.show", `{}`))
	assert.False(t, ok)
}

func TestTracker_SessionErrorCarriesNameAndMessage(t *testing.T) {
	t.Parallel()

	tr := opencode.NewTracker(opencode.Snapshot{})
	u, ok := tr.Apply(ev("session.error", `{"sessionID":"root","error":{"name":"ContextOverflowError","data":{"message":"too long"}}}`))
	require.True(t, ok)
	assert.Equal(t, opencode.Update{State: "error", Msg: "ContextOverflowError: too long", Progress: true}, u)
	u, _ = tr.Apply(ev("session.error", `{"error":{"name":"Plain"}}`))
	assert.Equal(t, "Plain", u.Msg)
}

func TestTracker_TheSnapshotSeedsBusyAndAsks(t *testing.T) {
	t.Parallel()

	snap := opencode.Snapshot{
		Sessions: []opencode.Session{{ID: "root"}, {ID: "kid", ParentID: "root"}},
		Status: map[string]struct {
			Type string `json:"type"`
		}{"root": {Type: "busy"}},
	}
	assert.Equal(t, "working", opencode.NewTracker(snap).State().State)

	snap.Permissions = []opencode.Ask{{ID: "k1", SessionID: "kid", Permission: "bash"}}
	assert.Equal(t, "working", opencode.NewTracker(snap).State().State)
	snap.Permissions = append(snap.Permissions, opencode.Ask{ID: "r1", SessionID: "root", Permission: "edit", Patterns: []string{"a.go"}})
	assert.Equal(t, opencode.Update{State: "blocked", Kind: "permission", Msg: "edit a.go"}, opencode.NewTracker(snap).State())
}

func serve(t *testing.T, h http.Handler) (*opencode.Client, int) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	n, err := strconv.Atoi(port)
	require.NoError(t, err)
	return opencode.NewClient(&http.Client{}, time.Second), n
}

func TestStream_ReadsDataLinesAndSkipsCommentsAndOtherFields(t *testing.T) {
	t.Parallel()

	client, port := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, ": hello\n\n"+
			"event: x\ndata: {\"type\":\"a\",\"properties\":{\"n\":1}}\n\n"+
			"data: {\"type\":\"b\",\"properties\":{}}\r\n\r\n"+
			"data: {\"type\":\"c\",\"properties\":{}}")
	}))
	s, err := client.Events(context.Background(), port)
	require.NoError(t, err)
	defer s.Close()

	var types []string
	for {
		e, err := s.Next(context.Background())
		if err != nil {
			break
		}
		types = append(types, e.Type)
	}
	assert.Equal(t, []string{"a", "b", "c"}, types)
}

func TestClient_AStatusThatIsNot200IsAnError(t *testing.T) {
	t.Parallel()

	client, port := serve(t, http.NotFoundHandler())

	assert.Error(t, client.Ready(context.Background(), port))
	_, err := client.Events(context.Background(), port)
	assert.Error(t, err)
	_, err = client.Snapshot(context.Background(), port)
	assert.Error(t, err)
}

func TestClient_SnapshotReadsTheFourEndpoints(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/session", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `[{"id":"a"},{"id":"b","parentID":"a"}]`)
	})
	mux.HandleFunc("/session/status", func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, `{"a":{"type":"busy"}}`) })
	mux.HandleFunc("/permission", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `[{"id":"p","sessionID":"a","permission":"bash","patterns":["x"]}]`)
	})
	mux.HandleFunc("/question", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `[{"id":"q","sessionID":"a","questions":[{"header":"h"}]}]`)
	})
	client, port := serve(t, mux)

	snap, err := client.Snapshot(context.Background(), port)

	require.NoError(t, err)
	assert.Equal(t, "b", snap.Sessions[1].ID)
	assert.Equal(t, "a", snap.Sessions[1].ParentID)
	assert.Equal(t, "busy", snap.Status["a"].Type)
	assert.Equal(t, "bash", snap.Permissions[0].Permission)
	assert.Equal(t, "h", snap.Questions[0].Questions[0].Header)
}

func TestFreePort_IsListenableAtOnceAndChangesBetweenCalls(t *testing.T) {
	t.Parallel()

	seen := map[int]bool{}
	for range 4 {
		port, err := opencode.FreePort(context.Background())
		require.NoError(t, err)
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		require.NoError(t, err)
		require.NoError(t, l.Close())
		seen[port] = true
	}
	assert.Greater(t, len(seen), 1)
}

func TestStream_NextReturnsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	client, port := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	s, err := client.Events(context.Background(), port)
	require.NoError(t, err)
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err = s.Next(ctx)

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}
