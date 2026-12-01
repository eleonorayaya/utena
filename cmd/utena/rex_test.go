//go:build rex

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eleonorayaya/utena/internal/rex"
)

const standInAgent = `report() { printf '\033]7501;state=%s%s\033\\' "$1" "$2"; }
report idle ''
while IFS= read -r line; do
  report working ''
  sleep 1
  report idle ":msg=$(printf 'got %s' "$line" | base64)"
done
`

func TestRex_WaitSendStatus(t *testing.T) {
	dir, err := os.MkdirTemp("", "utena")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	server := "unix://" + filepath.Join(dir, "rex.sock")
	t.Setenv("REX_SERVER", server)
	t.Setenv("REX_BLOCK", "")
	t.Setenv("REX_SESSION", "")
	config := filepath.Join(dir, "init.lua")
	writeFile(t, config, "")
	agent := filepath.Join(dir, "agent.sh")
	writeFile(t, agent, standInAgent)
	startServer(t, dir, server, config)

	var created struct {
		SessionID string `json:"session_id"`
	}
	rexJSON(t, &created, "new", "utena-test", "--json")
	var ran struct {
		BlockIDs []string `json:"block_ids"`
	}
	rexJSON(t, &ran, "run", "-s", created.SessionID, "--label", "agent", "--shell=none", "--focus=false", "--json", "--", "sh", agent)
	if len(ran.BlockIDs) == 0 {
		t.Fatal("rex run returned no block")
	}
	block := ran.BlockIDs[0]
	eventually(t, func() bool { return readRoot(t, block).State == "idle" })
	t.Setenv("REX_BLOCK", block)

	t.Run("status shows the pane", func(t *testing.T) {
		code, out := utena(t, "status")
		if code != exitOK || !strings.Contains(out, shortID(block)) || !strings.Contains(out, "agent") || !strings.Contains(out, "idle") {
			t.Fatalf("status did not show the idle agent pane")
		}
		code, out = utena(t, "status", "--json")
		var panes []paneStatus
		if err := json.Unmarshal([]byte(out), &panes); code != exitOK || err != nil {
			t.Fatalf("status --json: exit %d, %v", code, err)
		}
		found := false
		for _, p := range panes {
			found = found || (p.BlockID == block && p.Label == "agent" && p.Activity == "idle")
		}
		if !found {
			t.Fatalf("status --json did not list the idle agent pane")
		}
	})

	t.Run("wait on an idle pane returns at once", func(t *testing.T) {
		start := time.Now()
		code, out := utena(t, "wait", "--for", "5s")
		elapsed := time.Since(start)
		t.Logf("returned after %s", elapsed.Round(time.Millisecond))
		if code != exitOK || out != "idle\n" || elapsed > 2*time.Second {
			t.Fatalf("wait: exit %d, %q after %s", code, out, elapsed)
		}
	})

	t.Run("send --wait returns idle only after the working in between", func(t *testing.T) {
		before := readRoot(t, block)
		start := time.Now()
		code, out := utena(t, "send", "-b", block, "--wait", "hello")
		elapsed := time.Since(start)
		after := readRoot(t, block)
		t.Logf("returned after %s; idle before at %s, idle after at %s with msg %q",
			elapsed.Round(time.Millisecond), before.UpdatedAt.Format(time.RFC3339Nano), after.UpdatedAt.Format(time.RFC3339Nano), after.Msg)
		if code != exitOK || out != "idle\n" {
			t.Fatalf("send --wait: exit %d, %q", code, out)
		}
		if elapsed < time.Second {
			t.Fatalf("send --wait returned after %s, before the agent's 1s of work", elapsed)
		}
		if after.Msg != "got hello" || !after.UpdatedAt.After(before.UpdatedAt) {
			t.Fatalf("the agent had not finished the line when send --wait returned")
		}
		utena(t, "status")
	})
}

func utena(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := newApp(rex.NewCLI("rex"), nil, strings.NewReader(""), &stdout, &stderr).run(context.Background(), args)
	t.Logf("$ utena %s\n%s%s(exit %d)", strings.Join(args, " "), stdout.String(), stderr.String(), code)
	return code, stdout.String()
}

func startServer(t *testing.T, dir, server, config string) {
	t.Helper()
	logFile, err := os.Create(filepath.Join(dir, "server.log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("rex", "server", "run", "--listen", server, "--state-dir", filepath.Join(dir, "state"), "--config", config, "--restore=false")
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command("rex", "--autostart=false", "-S", server, "server", "stop").Run()
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		_ = logFile.Close()
	})
	eventually(t, func() bool {
		return exec.Command("rex", "--autostart=false", "-S", server, "server", "status").Run() == nil
	})
}

func rexJSON(t *testing.T, v any, args ...string) {
	t.Helper()
	out, err := exec.Command("rex", append([]string{"--autostart=false"}, args...)...).Output()
	if err != nil {
		t.Fatalf("rex %s: %v", strings.Join(args, " "), err)
	}
	if err := json.Unmarshal(out, v); err != nil {
		t.Fatalf("rex %s: %v", strings.Join(args, " "), err)
	}
}

func readRoot(t *testing.T, block string) rex.Record {
	t.Helper()
	records, err := rex.NewCLI("rex").ProgramStatus(context.Background(), rex.Target{Block: block})
	if err != nil {
		t.Fatal(err)
	}
	root, _ := rootRecord(records)
	return root
}

func eventually(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 15s")
		}
		<-tick.C
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
