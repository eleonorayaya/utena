//go:build remote

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/send"
	"github.com/eleonorayaya/utena/internal/status"
)

const standIn = `osc() { printf '\033]7501;state=%s:app=standin\033\\' "$1"; }
log=$1
osc idle
while read -r line; do
	printf '%s\n' "$line" >> "$log"
	osc working
	osc done
done
`

type secondServer struct {
	dir     string
	addr    string
	dead    string
	session string
	log     string
}

func rexCommand(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "rex", args...)
}

func rexOutput(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := rexCommand(ctx, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("rex %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func startSecondServer(t *testing.T) *secondServer {
	t.Helper()
	t.Setenv("REX_BLOCK", "")
	t.Setenv("REX_SESSION", "")
	t.Setenv("REX_CONFIG", "")

	dir, err := os.MkdirTemp("/tmp", "utena-remote-")
	if err != nil {
		t.Fatalf("make dir: %v", err)
	}
	s := &secondServer{
		dir:     dir,
		addr:    "unix://" + filepath.Join(dir, "r.sock"),
		dead:    "unix://" + filepath.Join(dir, "dead.sock"),
		session: "remote",
		log:     filepath.Join(dir, "agent.log"),
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	for name, content := range map[string]string{"init.lua": "", "standin.sh": standIn} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	serverLog, err := os.Create(filepath.Join(dir, "server.log"))
	if err != nil {
		t.Fatalf("create server log: %v", err)
	}
	t.Cleanup(func() { _ = serverLog.Close() })

	server := rexCommand(context.Background(),
		"server", "run",
		"--listen", s.addr,
		"--state-dir", filepath.Join(dir, "state"),
		"--config", filepath.Join(dir, "init.lua"),
		"--autostart=false",
	)
	server.Env = append(os.Environ(), "REX_SERVER="+s.dead)
	server.Stdout = serverLog
	server.Stderr = serverLog
	if err := server.Start(); err != nil {
		t.Fatalf("start rex server: %v", err)
	}
	exited := make(chan struct{})
	go func() {
		_ = server.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		stop := rexCommand(context.Background(), "-S", s.addr, "--autostart=false", "server", "stop")
		_ = stop.Run()
		select {
		case <-exited:
		case <-time.After(5 * time.Second):
			_ = server.Process.Kill()
			<-exited
		}
	})

	ready := false
	deadline := time.After(10 * time.Second)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for !ready {
		select {
		case <-exited:
			t.Fatalf("rex server exited early:\n%s", readFile(t, filepath.Join(dir, "server.log")))
		case <-deadline:
			t.Fatalf("rex server not ready:\n%s", readFile(t, filepath.Join(dir, "server.log")))
		case <-tick.C:
			ready = rexCommand(context.Background(), "-S", s.addr, "--autostart=false", "whoami").Run() == nil
		}
	}

	rexOutput(t, "-S", s.addr, "--autostart=false", "new", s.session)
	rexOutput(t, "-S", s.addr, "--autostart=false", "run", "-s", s.session, "--label", "agent", "--focus=false",
		"--", "sh", filepath.Join(dir, "standin.sh"), s.log)
	return s
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestRun_SendsToASecondRexServer(t *testing.T) {
	s := startSecondServer(t)
	client := rex.NewClient(rex.NewExec("rex"))
	service := services{send: send.NewService(client), status: status.NewService(client)}

	sendText := func(t *testing.T, restServer string, text string, extra ...string) (int, string, string) {
		t.Helper()
		t.Setenv("REX_SERVER", restServer)
		args := append([]string{"send"}, extra...)
		args = append(args, "-s", s.session, "-b", "agent", "--for", "20s", text)
		var stdout, stderr bytes.Buffer
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		code := run(ctx, args, &stdout, &stderr, service)
		return code, stdout.String(), stderr.String()
	}

	t.Run("A_dash_S_beats_a_dead_REX_SERVER", func(t *testing.T) {
		before := readFile(t, s.log)
		code, stdout, stderr := sendText(t, s.dead, "one", "-S", s.addr)

		if code != 0 || stdout != "done\n" {
			t.Fatalf("got exit %d and %q, want 0 and \"done\\n\" (stderr %q)", code, stdout, stderr)
		}
		if got := readFile(t, s.log); got != before+"one\n" {
			t.Fatalf("agent log %q, want %q", got, before+"one\n")
		}
	})

	t.Run("B_a_dead_dash_S_is_an_error_not_a_fallback", func(t *testing.T) {
		before := readFile(t, s.log)
		code, stdout, stderr := sendText(t, s.addr, "two", "-S", s.dead)

		if code != 4 {
			t.Fatalf("got exit %d, want 4 (stdout %q, stderr %q)", code, stdout, stderr)
		}
		if !strings.HasPrefix(stderr, "utena-next: resolve pane:") || !strings.Contains(stderr, s.dead[len("unix://"):]) {
			t.Fatalf("stderr %q is not a pane lookup error naming %s", stderr, s.dead)
		}
		if got := readFile(t, s.log); got != before {
			t.Fatalf("agent log %q, want %q", got, before)
		}
	})

	t.Run("C_REX_SERVER_alone", func(t *testing.T) {
		before := readFile(t, s.log)
		code, stdout, stderr := sendText(t, s.addr, "three")

		if code != 0 || stdout != "done\n" {
			t.Fatalf("got exit %d and %q, want 0 and \"done\\n\" (stderr %q)", code, stdout, stderr)
		}
		if got := readFile(t, s.log); got != before+"three\n" {
			t.Fatalf("agent log %q, want %q", got, before+"three\n")
		}
	})
}
