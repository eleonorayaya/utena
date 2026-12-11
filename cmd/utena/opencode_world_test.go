package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/opencode"
	"github.com/eleonorayaya/utena/internal/workspace"
)

var (
	ocHome             = "/home/test"
	wantOpenCodeScript = `cd "$HOME/utena/workspaces/$1" && w=$1 && n=$2 && p=$3 && shift 3 && export UTENA_WORKSPACE=$w UTENA_AGENT=$n && ur=$PWD && { x=${UTENA_REX:-$(command -v rex)}; [ -n "$x" ] && grep -q utena-agent-rex-stub "$x" 2>/dev/null && x=; if [ -n "$x" ]; then { mkdir -p "$ur/.utena/bin" && t=$ur/.utena/bin/rex.$$ && printf '%s\n' '#!/bin/sh' '# utena-agent-rex-stub' "echo 'utena: this agent must not run the real rex by accident; if the brief says to, run \"\$UTENA_REX\"' >&2" 'exit 97' >"$t" && chmod 755 "$t" && mv "$t" "$ur/.utena/bin/rex" && export UTENA_REX=$x PATH="$ur/.utena/bin:$PATH"; } || echo 'utena: could not write the rex stub; this agent has no guard' >&2; else echo 'utena: rex not found; this agent has no guard' >&2; fi; true; } && d=".utena/opencode/$n" && mkdir -p "$d/plugin" && printf '%s\n' '` + workspace.OpenCodeIdentity + `' > "$d/plugin/identity.js" && rm -f "$d/port" && printf '%s\n' "$p" > "$d/port.tmp" && mv "$d/port.tmp" "$d/port" && OPENCODE_DB="$PWD/$d/opencode.db" OPENCODE_DISABLE_PROJECT_CONFIG=1 OPENCODE_CONFIG_CONTENT="{\"plugin\":[\"file://$PWD/$d/plugin/identity.js\"]}" exec opencode --hostname 127.0.0.1 --port "$p" "$@"`

	ocReadyScreen   = " Ask anything…\n\n tab agents  ctrl+p commands\n"
	ocNoModelScreen = " Build · No provider selected\n\n Connect a provider\n\n tab agents  ctrl+p commands\n"
)

func testLocal() workspace.Local {
	return workspace.Local{Feed: opencode.NewClient(&http.Client{}, 2*time.Second), Home: ocHome}
}

func ocPortPath(ws, name string) string {
	return ocHome + "/utena/workspaces/" + ws + "/.utena/opencode/" + name + "/port"
}

type fakeOpenCode struct {
	srv *httptest.Server

	mu          sync.Mutex
	sessions    string
	status      string
	permissions string
	questions   string
	notReady    int
	conns       []chan string
	opened      int
	hits        []string
	onStream    func(o *fakeOpenCode)
}

func startOpenCode(t *testing.T, port int) *fakeOpenCode {
	t.Helper()
	o := newOpenCode(port)
	t.Cleanup(o.srv.Close)
	return o
}

func newOpenCode(port int) *fakeOpenCode {
	o := &fakeOpenCode{sessions: "[]", status: "{}", permissions: "[]", questions: "[]"}
	mux := http.NewServeMux()
	mux.HandleFunc("/event", o.events)
	mux.HandleFunc("/session/status", o.reply(func() string { return o.status }, true))
	mux.HandleFunc("/session", o.reply(func() string { return o.sessions }, false))
	mux.HandleFunc("/permission", o.reply(func() string { return o.permissions }, false))
	mux.HandleFunc("/question", o.reply(func() string { return o.questions }, false))
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		panic(err)
	}
	o.srv = httptest.NewUnstartedServer(mux)
	o.srv.Listener = ln
	o.srv.Start()
	return o
}

func (o *fakeOpenCode) port() int {
	return o.srv.Listener.Addr().(*net.TCPAddr).Port
}

func (o *fakeOpenCode) portText() string { return strconv.Itoa(o.port()) + "\n" }

func (o *fakeOpenCode) reply(body func() string, gate bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		o.hits = append(o.hits, r.URL.Path)
		if gate && o.notReady > 0 {
			o.notReady--
			o.mu.Unlock()
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		text := body()
		o.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, text)
	}
}

func (o *fakeOpenCode) events(w http.ResponseWriter, r *http.Request) {
	flusher := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	ch := make(chan string, 64)
	o.mu.Lock()
	o.conns = append(o.conns, ch)
	o.opened++
	hook := o.onStream
	o.mu.Unlock()
	_, _ = fmt.Fprint(w, "data: {\"type\":\"server.connected\",\"properties\":{}}\n\n")
	flusher.Flush()
	if hook != nil {
		hook(o)
	}
	for {
		select {
		case line, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprint(w, line)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (o *fakeOpenCode) endStreams() {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, ch := range o.conns {
		close(ch)
	}
	o.conns = nil
}

func (o *fakeOpenCode) emit(eventType, properties string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	line := fmt.Sprintf("data: {\"type\":%q,\"properties\":%s}\n\n", eventType, properties)
	for _, ch := range o.conns {
		ch <- line
	}
}

func (o *fakeOpenCode) streams() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.opened
}

func (o *fakeOpenCode) paths() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.hits...)
}

func (o *fakeOpenCode) set(f func(o *fakeOpenCode)) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f(o)
}

func busyStatus(session string) string {
	return `{"` + session + `":{"type":"busy"}}`
}

func statusEv(session, typ string) (string, string) {
	return "session.status", `{"sessionID":"` + session + `","status":{"type":"` + typ + `"}}`
}
