package workspace_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

const exportsPrefix = "export UTENA_WORKSPACE="

func TestLaunchScripts_ExportTheWorkspaceAndTheAgentBeforeTheProgram(t *testing.T) {
	t.Parallel()
	opts := workspace.LaunchOptions{Model: "m", Args: []string{"--x"}}
	oc := workspace.OpenCode{}
	tests := map[string]struct {
		script  string
		args    []string
		want    []string
		program string
	}{
		"claude launch": {
			script: func() string { s, _ := workspace.Claude{}.Launch("demo", "impl", "do it", "conv", opts); return s }(),
			args:   func() []string { _, a := workspace.Claude{}.Launch("demo", "impl", "do it", "conv", opts); return a }(),
			want:   []string{"demo", "impl", "do it", "conv", workspace.MergeProgram, workspace.MoveProgram, "--model", "m", "--x"}, program: "claude --settings",
		},
		"claude resume": {
			script: func() string { s, _ := workspace.Claude{}.Resume("demo", "impl", "conv", opts); return s }(),
			args:   func() []string { _, a := workspace.Claude{}.Resume("demo", "impl", "conv", opts); return a }(),
			want:   []string{"demo", "impl", "conv", workspace.MergeProgram, workspace.MoveProgram, "--model", "m", "--x"}, program: "claude --settings",
		},
		"opencode launch": {
			script: func() string { s, _ := oc.Launch("demo", "impl", "do it", "ses_1", opts); return s }(),
			args:   func() []string { _, a := oc.Launch("demo", "impl", "do it", "ses_1", opts); return a }(),
			want:   []string{"demo", "impl", "m", "ses_1", "--prompt", "do it", "--x"}, program: "exec opencode",
		},
		"opencode resume": {
			script: func() string { s, _ := oc.Resume("demo", "impl", "ses_1", opts); return s }(),
			args:   func() []string { _, a := oc.Resume("demo", "impl", "ses_1", opts); return a }(),
			want:   []string{"demo", "impl", "m", "ses_1", "--x"}, program: "exec opencode",
		},
		"opencode resume of a row without a session": {
			script: func() string { s, _ := oc.Resume("demo", "impl", "", opts); return s }(),
			args:   func() []string { _, a := oc.Resume("demo", "impl", "", opts); return a }(),
			want:   []string{"demo", "impl", "m", "", "--x"}, program: "exec opencode",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, tc.args)
			export := strings.Index(tc.script, exportsPrefix)
			program := strings.Index(tc.script, tc.program)
			assert.GreaterOrEqual(t, export, 0, tc.script)
			assert.Greater(t, program, export, "the exports come before the program: %s", tc.script)
			assert.Contains(t, tc.script, "UTENA_AGENT=")
			assert.NotContains(t, tc.script, "demo")
			assert.NotContains(t, tc.script, "impl")
		})
	}
}

func TestOpenCodeIdentity_HasNoSingleQuoteSoTheScriptCanPrintIt(t *testing.T) {
	t.Parallel()
	assert.NotContains(t, workspace.OpenCodeIdentity, "'")
}

func TestClaudeResumeScript_ExportsBeforeTheFirstClaudeSoItAppliesToBoth(t *testing.T) {
	t.Parallel()
	script, _ := workspace.Claude{}.Resume("demo", "impl", "conv", workspace.LaunchOptions{})

	assert.Equal(t, 1, strings.Count(script, "claude --settings"), "one function runs claude for the resume and the fallback")
	assert.Less(t, strings.Index(script, exportsPrefix), strings.Index(script, `rc "" `))
	assert.Equal(t, 1, strings.Count(script, exportsPrefix))
}

func TestClaudeScripts_TakeTheAgentNameInTheSamePlaceForLaunchAndResume(t *testing.T) {
	t.Parallel()
	_, launch := workspace.Claude{}.Launch("demo", "impl", "p", "conv", workspace.LaunchOptions{})
	_, resume := workspace.Claude{}.Resume("demo", "impl", "conv", workspace.LaunchOptions{})

	assert.Equal(t, []string{"demo", "impl"}, launch[:2])
	assert.Equal(t, []string{"demo", "impl"}, resume[:2])
}
