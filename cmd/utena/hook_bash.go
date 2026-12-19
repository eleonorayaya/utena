package main

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

const (
	hookBashTool         = "Bash"
	hookScriptCallPrefix = "repl_"
)

var hookAssignment = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*=")

// hookBash is the Claude Code PreToolUse hook that runs an agent's agent new (with a PROMPT) and agent send calls as
// background commands. It prints the hook output only for a call it changes, and prints nothing, exit 0, for every other
// input, including one it cannot read: the call then runs as the agent wrote it.
func hookBash(in io.Reader, out io.Writer) {
	if in == nil {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(in, 1<<20))
	if err != nil {
		return
	}
	updated, ok := backgroundedInput(raw)
	if !ok {
		return
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	err = enc.Encode(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PreToolUse", "updatedInput": updated}})
	if err != nil {
		return
	}
	_, _ = out.Write(buf.Bytes())
}

// backgroundedInput returns the tool input of the hook input with run_in_background true, when the call is one that
// should run in the background.
func backgroundedInput(raw []byte) (map[string]json.RawMessage, bool) {
	var in struct {
		ToolName  string                     `json:"tool_name"`
		ToolUseID string                     `json:"tool_use_id"`
		ToolInput map[string]json.RawMessage `json:"tool_input"`
	}
	if err := json.Unmarshal(raw, &in); err != nil || in.ToolInput == nil {
		return nil, false
	}
	// A script's own Bash calls (Code Mode) await the output, so they must stay in the foreground.
	if (in.ToolName != "" && in.ToolName != hookBashTool) || strings.HasPrefix(in.ToolUseID, hookScriptCallPrefix) {
		return nil, false
	}
	var command string
	if err := json.Unmarshal(in.ToolInput["command"], &command); err != nil {
		return nil, false
	}
	var already bool
	if v, has := in.ToolInput["run_in_background"]; has && json.Unmarshal(v, &already) == nil && already {
		return nil, false
	}
	if !runsATurn(command) {
		return nil, false
	}
	in.ToolInput["run_in_background"] = json.RawMessage("true")
	return in.ToolInput, true
}

// runsATurn reports whether command is one plain simple command, after leading VAR=value assignments, that is
// utena agent send WS.NAME TEXT or utena agent new WS.NAME PROMPT and waits for the turn. The flags are parsed with the
// flag sets of the real commands, so the two cannot drift.
func runsATurn(command string) bool {
	words, ok := shellWords(command)
	if !ok {
		return false
	}
	for len(words) > 0 && hookAssignment.MatchString(words[0]) {
		words = words[1:]
	}
	if len(words) < 3 || words[0] != "utena" || words[1] != "agent" {
		return false
	}
	var cmd *cobra.Command
	switch words[2] {
	case "send":
		cmd = newAgentSend(nil, hostLookup{}, nil)
	case "new":
		cmd = newAgentNew(nil, hostLookup{}, nil)
	default:
		return false
	}
	cmd.InitDefaultHelpFlag()
	if err := cmd.ParseFlags(words[3:]); err != nil {
		return false
	}
	flags := cmd.Flags()
	for _, name := range []string{"help", "no-wait", "w"} {
		if flags.Changed(name) {
			return false
		}
	}
	args := flags.Args()
	if cmd.Args != nil && cmd.Args(cmd, args) != nil {
		return false
	}
	// agent send's operands are exactly two; agent new needs its PROMPT, the second operand before any --.
	return words[2] == "send" || positionalCount(cmd, args) == 2
}

// shellWords splits command into the words a POSIX shell would run as one simple command. It reports false for
// anything else: a separator, a redirection, a substitution, a glob, a comment, an unbalanced quote.
func shellWords(command string) ([]string, bool) {
	var words []string
	var word strings.Builder
	started := false
	flush := func() {
		if started {
			words = append(words, word.String())
		}
		word.Reset()
		started = false
	}
	rs := []rune(command)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == ' ' || r == '\t':
			flush()
		case r == '\'':
			end := indexRune(rs, i+1, '\'')
			if end < 0 {
				return nil, false
			}
			word.WriteString(string(rs[i+1 : end]))
			started = true
			i = end
		case r == '"':
			i++
			for ; i < len(rs) && rs[i] != '"'; i++ {
				switch rs[i] {
				case '$', '`':
					return nil, false
				case '\\':
					if i+1 < len(rs) && strings.ContainsRune("$`\"\\\n", rs[i+1]) {
						i++
					}
				}
				word.WriteRune(rs[i])
			}
			if i >= len(rs) {
				return nil, false
			}
			started = true
		case r == '\\':
			if i+1 >= len(rs) || rs[i+1] == '\n' {
				return nil, false
			}
			i++
			word.WriteRune(rs[i])
			started = true
		case strings.ContainsRune(";&|<>()`$\n\r{}*?[]!", r), (r == '#' || r == '~') && !started:
			return nil, false
		default:
			word.WriteRune(r)
			started = true
		}
	}
	flush()
	return words, len(words) > 0
}

func indexRune(rs []rune, from int, r rune) int {
	for i := from; i < len(rs); i++ {
		if rs[i] == r {
			return i
		}
	}
	return -1
}
