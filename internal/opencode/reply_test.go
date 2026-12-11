package opencode

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestLastReply_IsTheLastAssistantTextOfTheNewestRootSession(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/session", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"old","time":{"updated":1}},{"id":"new","time":{"updated":9}},{"id":"child","parentID":"new","time":{"updated":99}}]`))
	})
	mux.HandleFunc("/session/new/message", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"info":{"role":"user"},"parts":[{"type":"text","text":"go"}]},{"info":{"role":"assistant"},"parts":[{"type":"text","text":"Done."},{"type":"tool"}]},{"info":{"role":"assistant"},"parts":[{"type":"tool"}]}]`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	_, portText, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)

	text, err := NewClient(srv.Client(), 2*time.Second).LastReply(context.Background(), port)
	require.NoError(t, err)
	require.Equal(t, "Done.", text)
}

func TestLastReply_ATurnWithNoTextHasNoReply(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/session", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"s","time":{"updated":1}}]`))
	})
	mux.HandleFunc("/session/s/message", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"info":{"role":"user"},"parts":[{"type":"text","text":"one"}]},{"info":{"role":"assistant"},"parts":[{"type":"text","text":"earlier"}]},{"info":{"role":"user"},"parts":[{"type":"text","text":"two"}]},{"info":{"role":"assistant"},"parts":[{"type":"tool"}]}]`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	_, portText, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)

	text, err := NewClient(srv.Client(), 2*time.Second).LastReply(context.Background(), port)
	require.NoError(t, err)
	require.Empty(t, text)
}
