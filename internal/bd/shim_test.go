package bd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func goodShimEnv(t *testing.T) []string {
	t.Helper()
	return []string{
		"PATH=/usr/bin:/bin",
		"DO_NOT_TRACK=1",
		"BEADS_DOLT_SHARED_SERVER=1",
		"BEADS_SHARED_SERVER_DIR=" + t.TempDir(),
		"BEADS_DOLT_SERVER_PORT=34567",
	}
}

func runShim(t *testing.T, shim *Shim, env []string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(shim.Path(), args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		return 0, string(out)
	}
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	return exitErr.ExitCode(), string(out)
}

func without(env []string, name string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, name+"=") {
			out = append(out, kv)
		}
	}
	return out
}

func with(env []string, kv string) []string {
	name, _, _ := strings.Cut(kv, "=")
	return append(without(env, name), kv)
}

func TestShim_RefusesUnsafeCalls(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		env  func([]string) []string
		args []string
	}{
		"missing shared directory":      {env: func(e []string) []string { return without(e, "BEADS_SHARED_SERVER_DIR") }},
		"empty shared directory":        {env: func(e []string) []string { return with(e, "BEADS_SHARED_SERVER_DIR=") }},
		"missing port":                  {env: func(e []string) []string { return without(e, "BEADS_DOLT_SERVER_PORT") }},
		"empty port":                    {env: func(e []string) []string { return with(e, "BEADS_DOLT_SERVER_PORT=") }},
		"shared server not 1":           {env: func(e []string) []string { return with(e, "BEADS_DOLT_SHARED_SERVER=0") }},
		"shared server missing":         {env: func(e []string) []string { return without(e, "BEADS_DOLT_SHARED_SERVER") }},
		"DO_NOT_TRACK not 1":            {env: func(e []string) []string { return with(e, "DO_NOT_TRACK=0") }},
		"DO_NOT_TRACK missing":          {env: func(e []string) []string { return without(e, "DO_NOT_TRACK") }},
		"BEADS_DIR set":                 {env: func(e []string) []string { return with(e, "BEADS_DIR=/x") }},
		"BEADS_DIR set but empty":       {env: func(e []string) []string { return with(e, "BEADS_DIR=") }},
		"BEADS_ACTOR set":               {env: func(e []string) []string { return with(e, "BEADS_ACTOR=a") }},
		"port 3308":                     {env: func(e []string) []string { return with(e, "BEADS_DOLT_SERVER_PORT=3308") }},
		":3308 in an argument":          {args: []string{"list", "localhost:3308"}},
		"=3308 in an argument":          {args: []string{"list", "--port=3308"}},
		"bare 3308 argument":            {args: []string{"list", "3308"}},
		":3308 in an environment value": {env: func(e []string) []string { return with(e, "SOME_URL=mysql://host:3308/db") }},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shim := NewShim(t)
			shim.ExpectRefusals()
			env := goodShimEnv(t)
			if tc.env != nil {
				env = tc.env(env)
			}
			args := tc.args
			if args == nil {
				args = []string{"list"}
			}

			code, out := runShim(t, shim, env, args...)

			assert.Equal(t, 97, code, out)
			assert.Contains(t, out, "refused")
			assert.Len(t, shim.Refusals(), 1)
			assert.Empty(t, shim.Calls())
		})
	}
}

func TestShim_AcceptsLookalikes(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	tmp := filepath.Join(t.TempDir(), "Test3308x", "001")
	require.NoError(t, os.MkdirAll(tmp, 0o700))

	code, out := runShim(t, shim, goodShimEnv(t), "-C", tmp, "list")
	assert.Equal(t, 0, code, out)
	code, out = runShim(t, shim, with(goodShimEnv(t), "BEADS_DOLT_SERVER_PORT=33080"), "list")
	assert.Equal(t, 0, code, out)
	code, out = runShim(t, shim, with(goodShimEnv(t), "BEADS_SHARED_SERVER_DIR="+tmp), "list", "x13308y")
	assert.Equal(t, 0, code, out)

	assert.Len(t, shim.Calls(), 3)
	assert.Empty(t, shim.Refusals())
}

type recorder struct {
	t        *testing.T
	cleanups []func()
	errors   []string
}

func (r *recorder) Helper()          {}
func (r *recorder) TempDir() string  { return r.t.TempDir() }
func (r *recorder) Cleanup(f func()) { r.cleanups = append(r.cleanups, f) }
func (r *recorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, strings.TrimSpace(strings.ReplaceAll(format, "%s", "")+strings.Join(toStrings(args), "")))
}

func toStrings(args []any) []string {
	var out []string
	for _, a := range args {
		if s, ok := a.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (r *recorder) finish() {
	for i := len(r.cleanups) - 1; i >= 0; i-- {
		r.cleanups[i]()
	}
}

func TestShim_UndeclaredRefusalIsReported(t *testing.T) {
	t.Parallel()
	rec := &recorder{t: t}
	shim := NewShim(rec)

	code, _ := runShim(t, shim, with(goodShimEnv(t), "BEADS_DIR=/x"), "list")
	rec.finish()

	assert.Equal(t, 97, code)
	require.Len(t, rec.errors, 1)
	assert.Contains(t, rec.errors[0], "BEADS_DIR is set")
}

func TestShim_DeclaredRefusalIsNotReported(t *testing.T) {
	t.Parallel()
	rec := &recorder{t: t}
	shim := NewShim(rec)
	shim.ExpectRefusals()

	runShim(t, shim, with(goodShimEnv(t), "BEADS_DIR=/x"), "list")
	rec.finish()

	assert.Empty(t, rec.errors)
}

func TestShim_ReplyAndRecordedArguments(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	shim.Reply("out", "", 0)

	code, out := runShim(t, shim, goodShimEnv(t), "a b", "", "c\nd")

	assert.Equal(t, 0, code)
	assert.Equal(t, "out", out)
	require.Len(t, shim.Calls(), 1)
	assert.Equal(t, []string{"a b", "", "c\nd"}, shim.Calls()[0].Args)
}

func TestShim_ReplyForWinsOverReplyForItsSubcommandOnly(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	shim.Reply("generic", "", 0)
	shim.ReplyFor("count", "counted", "oops", 7)

	code, out := runShim(t, shim, goodShimEnv(t), "--actor", "a", "-C", "/d", "count", "-l", "x")
	assert.Equal(t, 7, code)
	assert.Equal(t, "countedoops", out)
	code, out = runShim(t, shim, goodShimEnv(t), "--actor", "a", "-C", "/d", "ready")
	assert.Equal(t, 0, code)
	assert.Equal(t, "generic", out)
	code, out = runShim(t, shim, goodShimEnv(t), "count")
	assert.Equal(t, 7, code)
	assert.Equal(t, "countedoops", out)
	code, out = runShim(t, shim, goodShimEnv(t), "list", "count")
	assert.Equal(t, 0, code)
	assert.Equal(t, "generic", out)
}

func TestShim_ReplyWhenMatchesAPrefixOfTheArgumentsAfterTheRunnersFlags(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	shim.Reply("generic", "", 0)
	shim.ReplyFor("children", "for", "", 0)
	shim.ReplyWhen([]string{"children", "ut-1"}, "one", "", 0)
	run := func(args ...string) (int, string) {
		return runShim(t, shim, goodShimEnv(t), append([]string{"--actor", "a", "-C", "/d"}, args...)...)
	}

	_, out := run("children", "ut-1", "--json")
	assert.Equal(t, "one", out, "ReplyWhen beats ReplyFor")
	_, out = run("children", "ut-2", "--json")
	assert.Equal(t, "for", out)
	_, out = run("show", "ut-1")
	assert.Equal(t, "generic", out)
	_, out = run("x", "children", "ut-1")
	assert.Equal(t, "generic", out, "the prefix starts at the first argument")
	_, out = run("children", "ut-10")
	assert.Equal(t, "for", out, "whole arguments are compared, not characters")
}

func TestShim_ReplyWhenTheLongestPrefixWinsAndALaterRuleBreaksATie(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	shim.ReplyWhen([]string{"label", "add", "ut-1"}, "long", "", 3)
	shim.ReplyWhen([]string{"label"}, "short", "", 0)
	run := func(args ...string) (int, string) {
		return runShim(t, shim, goodShimEnv(t), append([]string{"--actor", "a", "-C", "/d"}, args...)...)
	}

	code, out := run("label", "add", "ut-1", "x")
	assert.Equal(t, 3, code)
	assert.Equal(t, "long", out)
	code, out = run("label", "add", "ut-2", "x")
	assert.Equal(t, 0, code)
	assert.Equal(t, "short", out)

	shim.ReplyWhen([]string{"label", "add", "ut-1"}, "later", "", 0)
	code, out = run("label", "add", "ut-1", "x")
	assert.Equal(t, 0, code)
	assert.Equal(t, "later", out)
}

func TestShim_ReplyWhenWithoutTheRunnersFlagsMatchesFromTheFirstArgument(t *testing.T) {
	t.Parallel()
	shim := NewShim(t)
	shim.ReplyWhen([]string{"show"}, "shown", "", 0)

	_, out := runShim(t, shim, goodShimEnv(t), "show", "ut-1")

	assert.Equal(t, "shown", out)
}
