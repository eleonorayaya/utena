package workspace_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/execfile"
	"github.com/eleonorayaya/utena/internal/workspace"
)

const probeProgram = `#!/bin/sh
echo "rex=$(command -v rex)"
echo "UTENA_REX=$UTENA_REX"
rex >/dev/null 2>"$PWD/stub.err"
echo "stub=$?"
[ -n "$UTENA_REX" ] && echo "real=$("$UTENA_REX")"
exit 0
`

type guardWorld struct {
	home, root, real string
	path             string
}

func newGuardWorld(t *testing.T, withRex bool) *guardWorld {
	t.Helper()
	dir := t.TempDir()
	g := &guardWorld{home: filepath.Join(dir, "home"), real: filepath.Join(dir, "real bin")}
	g.root = filepath.Join(g.home, "utena", "workspaces", "demo")
	bin := filepath.Join(dir, "bin")
	for _, d := range []string{g.root, bin, g.real} {
		noError(t, os.MkdirAll(d, 0o700))
	}
	for _, name := range []string{"claude", "opencode"} {
		noError(t, execfile.Write(filepath.Join(bin, name), []byte(probeProgram)))
	}
	g.path = bin + ":/usr/bin:/bin"
	if withRex {
		noError(t, execfile.Write(filepath.Join(g.real, "rex"), []byte("#!/bin/sh\necho realrex\n")))
		g.path = g.real + ":" + g.path
	}
	return g
}

func (g *guardWorld) run(t *testing.T, script string, args []string, env ...string) (string, string) {
	t.Helper()
	cmd := exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
	cmd.Env = append([]string{"HOME=" + g.home, "PATH=" + g.path}, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	noError(t, cmd.Run(), stderr.String())
	return stdout.String(), stderr.String()
}

type launcher struct {
	name   string
	script string
	args   []string
}

func launchers() []launcher { return launchersFor("impl") }

func launchersFor(agent string) []launcher {
	opts := workspace.LaunchOptions{}
	cs, ca := workspace.Claude{}.Launch("demo", agent, "", "conv", opts)
	rs, ra := workspace.Claude{}.Resume("demo", agent, "conv", opts)
	os, oa := workspace.OpenCode{}.Launch("demo", agent, "", "ses_1", opts)
	return []launcher{{"claude launch", cs, ca}, {"claude resume", rs, ra}, {"opencode launch", os, oa}}
}

func TestLaunchScripts_RexResolvesToARefusingStubAndUtenaRexIsTheRealOne(t *testing.T) {
	t.Parallel()
	for _, l := range launchers() {
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()
			g := newGuardWorld(t, true)
			stub := filepath.Join(g.root, ".utena", "bin", "rex")

			out, stderr := g.run(t, l.script, l.args)

			assert.Contains(t, out, "rex="+stub+"\n")
			assert.Contains(t, out, "UTENA_REX="+filepath.Join(g.real, "rex")+"\n")
			assert.Contains(t, out, "stub=97\n")
			assert.Contains(t, out, "real=realrex\n")
			assert.Empty(t, stderr)
			msg, err := os.ReadFile(filepath.Join(g.root, "stub.err"))
			noError(t, err)
			assert.Contains(t, string(msg), "must not run the real rex by accident")
			assert.Contains(t, string(msg), `"$UTENA_REX"`)
		})
	}
}

func TestLaunchScripts_AnInheritedUtenaRexIsKept(t *testing.T) {
	t.Parallel()
	g := newGuardWorld(t, true)
	other := filepath.Join(g.real, "other")
	noError(t, execfile.Write(other, []byte("#!/bin/sh\necho other\n")))
	l := launchers()[0]

	out, _ := g.run(t, l.script, l.args, "UTENA_REX="+other)

	assert.Contains(t, out, "UTENA_REX="+other+"\n")
	assert.Contains(t, out, "real=other\n")
	assert.Contains(t, out, "stub=97\n")
}

func TestLaunchScripts_ARexThatIsAlreadyTheStubIsNotCapturedAndTheAgentIsToldItHasNoGuard(t *testing.T) {
	t.Parallel()
	g := newGuardWorld(t, true)
	l := launchers()[0]
	g.run(t, l.script, l.args)
	g.path = filepath.Join(g.root, ".utena", "bin") + ":" + strings.TrimPrefix(g.path, g.real+":")

	out, stderr := g.run(t, l.script, l.args)

	assert.Contains(t, out, "UTENA_REX=\n")
	assert.Contains(t, stderr, "utena: rex not found; this agent has no guard")
	assert.NotContains(t, out, "real=")
}

func TestLaunchScripts_WithNoRexThePathIsLeftAloneAndOneLineSaysSo(t *testing.T) {
	t.Parallel()
	for _, l := range launchers() {
		t.Run(l.name, func(t *testing.T) {
			t.Parallel()
			g := newGuardWorld(t, false)

			out, stderr := g.run(t, l.script, l.args)

			assert.Equal(t, "utena: rex not found; this agent has no guard\n", stderr)
			assert.Contains(t, out, "rex=\n")
			assert.Contains(t, out, "UTENA_REX=\n")
			_, err := os.Stat(filepath.Join(g.root, ".utena", "bin", "rex"))
			assert.True(t, os.IsNotExist(err))
		})
	}
}

func TestLaunchScripts_StartedTogetherLeaveOneGoodStub(t *testing.T) {
	t.Parallel()
	g := newGuardWorld(t, true)
	var wg sync.WaitGroup
	outs := make([]string, 8)
	for i := range outs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l := launchersFor("agent" + strconv.Itoa(i))[i%3]
			cmd := exec.Command("sh", append([]string{"-c", l.script, "sh"}, l.args...)...)
			cmd.Env = []string{"HOME=" + g.home, "PATH=" + g.path}
			b, _ := cmd.Output()
			outs[i] = string(b)
		}()
	}
	wg.Wait()

	for _, out := range outs {
		assert.Contains(t, out, "stub=97\n")
	}
	data, err := os.ReadFile(filepath.Join(g.root, ".utena", "bin", "rex"))
	noError(t, err)
	assert.Contains(t, string(data), "utena-agent-rex-stub")
	assert.True(t, strings.HasSuffix(string(data), "exit 97\n"))
	entries, err := os.ReadDir(filepath.Join(g.root, ".utena", "bin"))
	noError(t, err)
	assert.Len(t, entries, 1, "no temp file is left")
}

func noError(t *testing.T, err error, msg ...any) {
	t.Helper()
	if err != nil {
		t.Fatal(append([]any{err}, msg...)...)
	}
}
