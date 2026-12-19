package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/eleonorayaya/utena/internal/rex"
	"github.com/eleonorayaya/utena/internal/workspace"
)

func bashInput(id, command string, extra string) string {
	b, _ := json.Marshal(command)
	return `{"session_id":"s","tool_name":"Bash","tool_use_id":"` + id + `","tool_input":{"command":` + string(b) + extra + `}}`
}

func TestHookBash_DecidesWhichCallsRunInTheBackground(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		command string
		id      string
		extra   string
		want    bool
	}{
		{"send", "utena agent send ws.a 'do it'", "toolu_1", "", true},
		{"send, double quoted text", `utena agent send ws.a "do it"`, "toolu_1", "", true},
		{"new with a prompt", "utena agent new ws.a 'build it'", "toolu_1", "", true},
		{"VAR=x prefix", "UTENA_X=1 FOO='a b' utena agent send ws.a hi", "toolu_1", "", true},
		{"flags with values", "utena agent new --model opus --tag t1 --tag t2 --task ut-abc --kind claude ws.a 'go'", "toolu_1", "", true},
		{"flags after the operands", "utena agent send ws.a hi --foo=1", "toolu_1", "", false},
		{"pass-through args after --", "utena agent new ws.a 'go' -- --effort high", "toolu_1", "", true},
		{"pass-through args, no prompt", "utena agent new ws.a -- --effort high", "toolu_1", "", false},
		{"prompt with semicolon", "utena agent send ws.a 'one; two'", "toolu_1", "", true},
		{"prompt with &&", `utena agent new ws.a "one && two"`, "toolu_1", "", true},
		{"prompt with a pipe and a quote", `utena agent send ws.a 'it | is'`, "toolu_1", "", true},
		{"multi-line quoted text", "utena agent send ws.a 'a\nb'", "toolu_1", "", true},
		{"escaped space", "utena agent send ws.a hello\\ world", "toolu_1", "", true},
		{"new without a prompt", "utena agent new ws.a", "toolu_1", "", false},
		{"new without a prompt, with flags", "utena agent new --model m ws.a", "toolu_1", "", false},
		{"send --no-wait", "utena agent send --no-wait ws.a hi", "toolu_1", "", false},
		{"new --no-wait", "utena agent new ws.a hi --no-wait", "toolu_1", "", false},
		{"send --help", "utena agent send --help", "toolu_1", "", false},
		{"send -h", "utena agent send -h ws.a hi", "toolu_1", "", false},
		{"unknown flag", "utena agent send --nope ws.a hi", "toolu_1", "", false},
		{"send missing text", "utena agent send ws.a", "toolu_1", "", false},
		{"send too many operands", "utena agent send ws.a a b", "toolu_1", "", false},
		{"another agent command", "utena agent ls ws", "toolu_1", "", false},
		{"another command", "utena work show ut-1", "toolu_1", "", false},
		{"not utena", "echo utena agent send ws.a hi", "toolu_1", "", false},
		{"compound ;", "utena agent send ws.a hi; echo x", "toolu_1", "", false},
		{"compound &&", "utena agent send ws.a hi && echo x", "toolu_1", "", false},
		{"compound ||", "utena agent send ws.a hi || echo x", "toolu_1", "", false},
		{"cd prefix", "cd /x && utena agent send ws.a hi", "toolu_1", "", false},
		{"pipeline", "utena agent send ws.a hi | tee out", "toolu_1", "", false},
		{"background &", "utena agent send ws.a hi &", "toolu_1", "", false},
		{"newline", "utena agent send ws.a hi\necho x", "toolu_1", "", false},
		{"command substitution", "utena agent send ws.a $(date)", "toolu_1", "", false},
		{"substitution in double quotes", `utena agent send ws.a "$(date)"`, "toolu_1", "", false},
		{"variable", "utena agent send ws.a $X", "toolu_1", "", false},
		{"backticks", "utena agent send ws.a `date`", "toolu_1", "", false},
		{"redirection", "utena agent send ws.a hi > out", "toolu_1", "", false},
		{"subshell", "(utena agent send ws.a hi)", "toolu_1", "", false},
		{"glob", "utena agent send ws.a *", "toolu_1", "", false},
		{"unbalanced quote", "utena agent send ws.a 'hi", "toolu_1", "", false},
		{"empty command", "", "toolu_1", "", false},
		{"a script's call", "utena agent send ws.a hi", "repl_76336a12", "", false},
		{"already in the background", "utena agent send ws.a hi", "toolu_1", `,"run_in_background":true`, false},
		{"background false", "utena agent send ws.a hi", "toolu_1", `,"run_in_background":false`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			hookBash(strings.NewReader(bashInput(tt.id, tt.command, tt.extra)), &out)
			if !tt.want {
				equal(t, "", out.String())
				return
			}
			var got struct {
				Output struct {
					Event    string                     `json:"hookEventName"`
					Decision *string                    `json:"permissionDecision"`
					Updated  map[string]json.RawMessage `json:"updatedInput"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("output %q: %v", out.String(), err)
			}
			equal(t, "PreToolUse", got.Output.Event)
			if got.Output.Decision != nil {
				t.Errorf("permissionDecision is set: %s", *got.Output.Decision)
			}
			equal(t, "true", string(got.Output.Updated["run_in_background"]))
			var command string
			_ = json.Unmarshal(got.Output.Updated["command"], &command)
			equal(t, tt.command, command)
		})
	}
}

func TestHookBash_UnreadableInputPrintsNothing(t *testing.T) {
	t.Parallel()

	inputs := []string{
		"", "not json", "{", "[]", "null", "{}",
		`{"tool_input":{}}`,
		`{"tool_input":{"command":5}}`,
		`{"tool_input":null}`,
		`{"tool_name":"Monitor","tool_input":{"command":"utena agent send ws.a hi"}}`,
	}
	for _, in := range inputs {
		var out bytes.Buffer
		hookBash(strings.NewReader(in), &out)
		equal(t, "", out.String(), "input %q", in)
	}
	hookBash(nil, &bytes.Buffer{})
}

func TestHookBash_KeepsEveryOtherInputField(t *testing.T) {
	t.Parallel()

	in := `{"tool_use_id":"toolu_1","tool_input":{"command":"utena agent send ws.a 'a<b'","description":"tell it","timeout":120000,"dangerouslyDisableSandbox":false,"extra":{"k":[1,2]}}}`
	var out bytes.Buffer
	hookBash(strings.NewReader(in), &out)
	equal(t, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","updatedInput":{"command":"utena agent send ws.a 'a<b'","dangerouslyDisableSandbox":false,"description":"tell it","extra":{"k":[1,2]},"run_in_background":true,"timeout":120000}}}`+"\n", out.String())
}

func TestHookBash_CommandExitsZero(t *testing.T) {
	t.Parallel()

	for _, in := range []string{"", "garbage", bashInput("toolu_1", "utena agent send ws.a hi", "")} {
		env := testEnv()
		env.stdin = strings.NewReader(in)
		code, stdout, stderr := runApp(context.Background(), env, &rex.FakeRunner{}, &workspace.FakeFiles{}, "hook", "bash")
		equal(t, 0, code, stderr)
		equal(t, "", stderr)
		equal(t, strings.Contains(in, "utena agent send"), strings.Contains(stdout, "run_in_background"))
	}
}
