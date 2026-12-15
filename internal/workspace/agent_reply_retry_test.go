package workspace

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/opencode"

	"github.com/stretchr/testify/require"
)

type seqFiles struct {
	Files
	reads []string
	n     int
}

func (f *seqFiles) ReadFile(context.Context, string) (string, error) {
	i := min(f.n, len(f.reads)-1)
	f.n++
	if f.reads[i] == "ERR" {
		return "", errors.New("missing")
	}
	return f.reads[i], nil
}

func claudeSource(files Files, wait time.Duration) ReplySource {
	id := "conv"
	return ReplySource{Files: files, Home: "/h", Workspace: "ws", Name: "a", ConversationID: &id, Wait: wait, Poll: time.Millisecond}
}

func TestClaudeFinalMessage_RetriesUntilTheFinalEntryAppears(t *testing.T) {
	t.Parallel()

	user := `{"type":"user","message":{"content":"go"}}` + "\n"
	final := user + `{"type":"assistant","message":{"content":[{"type":"text","text":"done it"}]}}` + "\n"
	files := &seqFiles{reads: []string{"ERR", user, final}}

	require.Equal(t, "done it", Claude{}.FinalMessage(context.Background(), claudeSource(files, time.Second)))
	require.Equal(t, 3, files.n)
}

func TestClaudeFinalMessage_GivesUpAfterTheBound(t *testing.T) {
	t.Parallel()

	files := &seqFiles{reads: []string{`{"type":"user","message":{"content":"go"}}`}}

	require.Empty(t, Claude{}.FinalMessage(context.Background(), claudeSource(files, 30*time.Millisecond)))
	require.Greater(t, files.n, 1)

	src := claudeSource(files, time.Second)
	src.ConversationID = nil
	require.Empty(t, Claude{}.FinalMessage(context.Background(), src))
}

func TestOpenCodeFinalMessage_RetriesUntilTheReplyAppears(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/session":
			_, _ = w.Write([]byte(`[{"id":"s1"}]`))
		case calls.Add(1) < 3:
			_, _ = w.Write([]byte(`[{"info":{"role":"user"},"parts":[{"type":"text","text":"go"}]}]`))
		default:
			_, _ = w.Write([]byte(`[{"info":{"role":"user"},"parts":[{"type":"text","text":"go"}]},{"info":{"role":"assistant"},"parts":[{"type":"text","text":"all done"}]}]`))
		}
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(u.Port())
	require.NoError(t, err)

	src := ReplySource{
		Feed: opencode.NewClient(srv.Client(), time.Second), Home: "/h", Workspace: "ws", Name: "a",
		ReadPort: func(context.Context, string) (int, error) { return port, nil },
		Wait:     time.Second, Poll: time.Millisecond,
	}
	require.Equal(t, "all done", OpenCode{}.FinalMessage(context.Background(), src))
	require.GreaterOrEqual(t, calls.Load(), int32(3))

	src.ReadPort = func(context.Context, string) (int, error) { return 0, errors.New("no port") }
	src.Wait = 20 * time.Millisecond
	require.Empty(t, OpenCode{}.FinalMessage(context.Background(), src))
}
