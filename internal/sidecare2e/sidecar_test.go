package sidecare2e

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The end-to-end test builds the utena CLI and runs "utena server bd" with the
// real bd against a real Dolt that the test starts after the sidecar.

type e2eProc struct {
	cmd  *exec.Cmd
	mu   sync.Mutex
	log  bytes.Buffer
	done chan struct{}
}

func (p *e2eProc) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.log.Write(b)
}

func (p *e2eProc) output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.log.String()
}

func (p *e2eProc) stop() {
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(10 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

func e2eStart(t *testing.T, dir string, env []string, name string, args ...string) *e2eProc {
	t.Helper()
	p := &e2eProc{done: make(chan struct{})}
	p.cmd = exec.Command(name, args...)
	p.cmd.Dir, p.cmd.Env = dir, env
	p.cmd.Stdout, p.cmd.Stderr = p, p
	require.NoError(t, p.cmd.Start())
	go func() {
		_ = p.cmd.Wait()
		close(p.done)
	}()
	t.Cleanup(func() {
		p.stop()
		if t.Failed() {
			t.Logf("%s: %s", filepath.Base(name), p.output())
		}
	})
	return p
}

func (p *e2eProc) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func e2eFreePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

func e2eEventually(t *testing.T, what string, ready func() bool) {
	t.Helper()
	deadline := time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) {
		if ready() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("%s did not happen", what)
}

func TestServerBD_EndToEnd_TheSidecarWaitsForADoltStartedAfterIt(t *testing.T) {
	bdPath, err := exec.LookPath("bd")
	if err != nil {
		t.Skip("bd is not on the PATH")
	}
	doltPath, err := exec.LookPath("dolt")
	if err != nil {
		t.Skip("dolt is not on the PATH")
	}
	base := t.TempDir()
	home := filepath.Join(base, "home")
	require.NoError(t, os.MkdirAll(home, 0o700))
	baseEnv := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "DOLT_ROOT_PATH=" + home}
	for _, kv := range [][]string{{"user.name", "e2e"}, {"user.email", "e2e@example.com"}} {
		cmd := exec.Command(doltPath, "config", "--global", "--add", kv[0], kv[1])
		cmd.Env = baseEnv
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}

	utena := filepath.Join(base, "bin", "utena")
	build := exec.Command("go", "build", "-o", utena, "github.com/eleonorayaya/utena/cmd/utena")
	out, err := build.CombinedOutput()
	require.NoError(t, err, string(out))

	t.Cleanup(func() {
		_ = exec.Command("pkill", "-f", "db-proxy-child --root "+regexp.QuoteMeta(base)).Run()
	})

	startDolt := func(dataDir string, port int) *e2eProc {
		require.NoError(t, os.MkdirAll(dataDir, 0o700))
		return e2eStart(t, dataDir, baseEnv, doltPath, "sql-server", "--host", "127.0.0.1", "--port", strconv.Itoa(port))
	}
	dolt := func(port int) bool {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}
	type rig struct {
		dir, shared, serve string
		doltPort           int
		env                []string
	}
	newRig := func(name string) rig {
		root := filepath.Join(base, name)
		r := rig{dir: filepath.Join(root, "work"), shared: filepath.Join(root, "shared"), doltPort: e2eFreePort(t), serve: net.JoinHostPort("127.0.0.1", strconv.Itoa(e2eFreePort(t)))}
		r.env = append(append([]string{}, baseEnv...),
			"UTENA_WORK_DIR="+r.dir, "UTENA_WORK_SHARED_DIR="+r.shared, "UTENA_WORK_HOST=127.0.0.1",
			"UTENA_WORK_PORT="+strconv.Itoa(r.doltPort), "UTENA_WORK_SERVE_ADDR="+r.serve,
			"UTENA_WORK_TIMEOUT=60s", "UTENA_WORK_INIT_TIMEOUT=2m")
		return r
	}
	startSidecar := func(r rig) *e2eProc {
		return e2eStart(t, base, r.env, utena, "server", "bd")
	}
	contextStatus := func(r rig) int {
		token, err := os.ReadFile(filepath.Join(r.dir, ".beads", "serve-token"))
		if err != nil {
			return 0
		}
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+r.serve+"/v0/beads/context", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	_ = bdPath

	waitsThenServes := func(t *testing.T, r rig, dataDir string) {
		sidecar := startSidecar(r)
		pid := sidecar.cmd.Process.Pid
		e2eEventually(t, "the waiting line", func() bool {
			require.False(t, sidecar.exited(), "the sidecar exited: %s", sidecar.output())
			return strings.Contains(sidecar.output(), "waiting for the work database server at 127.0.0.1:"+strconv.Itoa(r.doltPort))
		})
		time.Sleep(2 * time.Second)
		require.False(t, sidecar.exited(), "the sidecar exited while Dolt was down: %s", sidecar.output())
		require.False(t, dolt(r.doltPort))

		startDolt(dataDir, r.doltPort)

		e2eEventually(t, "an authenticated GET /v0/beads/context answering 200", func() bool {
			require.False(t, sidecar.exited(), "the sidecar exited: %s", sidecar.output())
			return contextStatus(r) == http.StatusOK
		})
		assert.Equal(t, pid, sidecar.cmd.Process.Pid)
		assert.Contains(t, sidecar.output(), "the work database server answered at 127.0.0.1:"+strconv.Itoa(r.doltPort))
		assert.Equal(t, 1, strings.Count(sidecar.output(), "waiting for the work database server"), sidecar.output())
		require.False(t, sidecar.exited())
		sidecar.stop()
	}

	t.Run("an empty work directory", func(t *testing.T) {
		r := newRig("empty")
		waitsThenServes(t, r, filepath.Join(base, "empty", "dolt"))
	})

	t.Run("a work directory that already has .beads", func(t *testing.T) {
		r := newRig("prepared")
		dataDir := filepath.Join(base, "prepared", "dolt")
		// Prepare the work directory with a Dolt that is up, then stop both.
		d := startDolt(dataDir, r.doltPort)
		e2eEventually(t, "dolt", func() bool { return dolt(r.doltPort) })
		first := startSidecar(r)
		e2eEventually(t, "the first sidecar serving", func() bool {
			require.False(t, first.exited(), "the first sidecar exited: %s", first.output())
			return contextStatus(r) == http.StatusOK
		})
		first.stop()
		d.stop()
		require.FileExists(t, filepath.Join(r.dir, ".beads", "metadata.json"))
		require.False(t, dolt(r.doltPort))

		waitsThenServes(t, r, dataDir)
	})
}
