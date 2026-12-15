package workspace

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

// claudeDir sets $w, the workspace root. A checkout is a folder in it with a `.git` file (what
// `workspace checkout` makes); `docs`, dot folders and a user-made clone (a `.git` folder) are not.
const claudeDir = `w="$HOME/utena/workspaces/$1"`

const claudeEachCheckout = `for _d in "$w"/*/; do [ -f "${_d}.git" ] && `

// rexGuard puts a `rex` that refuses ahead of the real one on the agent's PATH and
// hands the real one to utena as UTENA_REX. $ur is the workspace root. It runs before
// the first program so a resume and a park wake keep it. When the only rex on PATH is
// the stub itself and UTENA_REX is unset, nothing is found and the agent gets the
// no-guard line: that is deliberate, capturing the stub would make every utena call exit 97.
// The 97 is the norex guard's exit code (internal/norex), written here too.
const rexGuard = `{ x=${UTENA_REX:-$(command -v rex)}; [ -n "$x" ] && grep -q utena-agent-rex-stub "$x" 2>/dev/null && x=; if [ -n "$x" ]; then { mkdir -p "$ur/.utena/bin" && t=$ur/.utena/bin/rex.$$ && printf '%s\n' '#!/bin/sh' '# utena-agent-rex-stub' "echo 'utena: this agent must not run the real rex by accident; if the brief says to, run \"\$UTENA_REX\"' >&2" 'exit 97' >"$t" && chmod 755 "$t" && mv "$t" "$ur/.utena/bin/rex" && export UTENA_REX=$x PATH="$ur/.utena/bin:$PATH"; } || echo 'utena: could not write the rex stub; this agent has no guard' >&2; else echo 'utena: rex not found; this agent has no guard' >&2; fi; true; }`

// cl also starts claude with nonessential traffic and telemetry off (the two env vars) and with
// --strict-mcp-config plus an empty MCP config, so an agent never asks about telemetry hosts or the
// user's MCP hosts. They come before "$@", so arguments after -- to agent new still reach claude.
//
// cs prints the one --settings value (merge.pl over every checkout). cl runs claude with it and one
// --add-dir per checkout. cm moves the conversation file of an agent that an earlier utena started in a
// checkout to the root's Claude folder (move.pl). $pm and $pv are the two programs, handed to the script
// as arguments like the trust program.
const claudeFuncs = `cs() { set --; ` + claudeEachCheckout + `set -- "$@" "${_d%/}"; done; perl -e "$pm" "$@" || { echo "utena: the checkouts' settings are not applied (perl failed or is missing)" >&2; echo '{"tui":"default"}'; }; }; cl() { ` + claudeEachCheckout + `set -- --add-dir "${_d%/}" "$@"; done; CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_TELEMETRY=1 claude --settings "$(cs)" --strict-mcp-config --mcp-config '{"mcpServers":{}}' "$@"; }; cm() { set --; ` + claudeEachCheckout + `set -- "$@" "${_d%/}"; done; perl -e "$pv" "${CLAUDE_CONFIG_DIR:-$HOME/.claude}/projects" "$i" "$PWD" "$@" 2>/dev/null; true; }; `

const claudeParkFuncs = claudeFuncs + `rc() { q=$1; shift; cm; cl "$@" --resume "$i" ${q:+-- "$q"}; c=$?; [ "$c" -eq 0 ] || [ -f "$f" ] || { cl "$@" --session-id "$i" ${q:+-- "$q"}; c=$?; }; }; pw() { m=$(wc -l <"$f"); m=$((m-1)); set --; k=0; { while [ "$k" -lt "$m" ]; do IFS= read -r l; set -- "$@" "$l"; k=$((k+1)); done; IFS= read -r wp; } <"$f"; printf 'parked %s: waiting for: %s\n' "$UTENA_AGENT" "$*"; while :; do utena work watch --once "$@"; s=$?; case $s in 0) break ;; 4|5) sleep 30 ;; *) wp="park: work watch exited $s; the condition was not met. $wp"; break ;; esac; done; rm -f "$f"; }; `

const claudeParkLoop = `while [ -f "$f" ]; do pw; rc "$wp" "$@"; done; exit "$c"`

const claudeScript = claudeDir + `; cd "$w" && export UTENA_WORKSPACE=$1 UTENA_AGENT=$2 && ur=$w && ` + rexGuard + ` && f=$w/.utena/park/$2 && rm -f "$f" && p=$3 && i=$4 && pm=$5 && pv=$6 && shift 6 && { ` + claudeParkFuncs + `cl --session-id "$i" "$@" ${p:+-- "$p"}; c=$?; ` + claudeParkLoop + `; }`

const claudeResumeScript = claudeDir + `; cd "$w" || exit 1; export UTENA_WORKSPACE=$1 UTENA_AGENT=$2; ur=$w; ` + rexGuard + `; f=$w/.utena/park/$2; rm -f "$f"; i=$3; pm=$4; pv=$5; shift 5; ` + claudeParkFuncs + `rc "" "$@"; ` + claudeParkLoop

const trustMsg = "trust this folder"

const (
	exitTrustNoUtena = 8
	exitTrustNoFile  = 20
	exitTrustShape   = 21
	exitTrustWrite   = 22
	exitTrustChanged = 23
	exitTrustNoPerl  = 24
)

//go:embed trust.sh
var TrustScript string

//go:embed trust.pl
var TrustProgram string

//go:embed merge.pl
var MergeProgram string

//go:embed move.pl
var MoveProgram string

type Claude struct{}

var _ Kind = Claude{}

func (Claude) Name() string { return "claude" }

func (Claude) NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func claudeOptionArgs(opts LaunchOptions) []string {
	var args []string
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	return append(args, opts.Args...)
}

func (Claude) Launch(ws, name, prompt, id string, opts LaunchOptions) (string, []string) {
	return claudeScript, append([]string{ws, name, prompt, id, MergeProgram, MoveProgram}, claudeOptionArgs(opts)...)
}

func (Claude) Resume(ws, name, id string, opts LaunchOptions) (string, []string) {
	return claudeResumeScript, append([]string{ws, name, id, MergeProgram, MoveProgram}, claudeOptionArgs(opts)...)
}

func (Claude) CheckOptions(LaunchOptions) error {
	return nil
}

func (Claude) Prepare(ctx context.Context, client *rex.Client, target rex.Target, _ string) error {
	err := client.RunScript(ctx, target, TrustScript, []string{TrustProgram})
	if err == nil {
		return nil
	}
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return classifyStep("trust", err)
	}
	messages := map[int]string{
		exitTrustNoFile:  "~/.claude.json not found on the host; run claude there once",
		exitTrustShape:   "~/.claude.json not changed: not in the expected shape",
		exitTrustWrite:   "could not write ~/.claude.json; it was left as it was",
		exitTrustChanged: "~/.claude.json kept changing; try again",
		exitTrustNoPerl:  "perl with JSON::PP not found on the host",
	}
	if exitErr.Status == exitTrustNoUtena {
		return &Error{Code: ExitRex, Err: errors.New("trust: ~/utena not found on the host")}
	}
	if msg, ok := messages[exitErr.Status]; ok {
		return &Error{Code: ExitRex, Err: errors.New("trust: " + msg)}
	}
	return classifyStep("trust", err)
}

func (Claude) Ready(ctx context.Context, client *rex.Client, pane Pane) error {
	record, err := newRootFeed(client, pane).next(ctx)
	if err != nil {
		return &StepError{Step: "ready", Err: err}
	}
	if record.State == "blocked" && record.Kind == "permission" && record.Msg == trustMsg {
		return stepErrorf("trust", "the dialog is still showing")
	}
	return nil
}

var notAlnum = regexp.MustCompile("[^A-Za-z0-9]")

// FinalMessage reads the conversation's transcript under ~/.claude/projects until it holds the
// turn's final message, for at most src.Wait.
func (Claude) FinalMessage(ctx context.Context, src ReplySource) string {
	if src.ConversationID == nil {
		return ""
	}
	dir := notAlnum.ReplaceAllString(path.Join(src.Home, root, src.Workspace), "-")
	file := path.Join(src.Home, ".claude", "projects", dir, *src.ConversationID+".jsonl")
	ctx, cancel := context.WithTimeout(ctx, src.Wait)
	defer cancel()
	for {
		if text, err := src.Files.ReadFile(ctx, file); err == nil {
			if reply := lastClaudeReply(text); reply != "" {
				return reply
			}
		}
		if sleepFor(ctx, src.Poll) != nil {
			return ""
		}
	}
}

// lastClaudeReply is the final message of the last turn of a Claude conversation file (one JSON
// object per line): the text of the assistant entries after the last user entry (a prompt or a tool
// result) and after the last entry that calls a tool. Claude Code writes one entry per content block,
// so the final message can span several entries. A turn whose last assistant entry calls a tool has
// not ended on text: a sentence before the call is mid-turn, so there is no reply.
func lastClaudeReply(transcript string) string {
	lines := strings.Split(transcript, "\n")
	var parts []string
	for i := len(lines) - 1; i >= 0; i-- {
		var entry struct {
			Type    string `json:"type"`
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(lines[i]), &entry) != nil {
			continue
		}
		if entry.Type == "user" {
			break
		}
		if entry.Type != "assistant" {
			continue
		}
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(entry.Message.Content, &blocks) != nil {
			continue
		}
		var texts []string
		toolCall := false
		for _, b := range blocks {
			switch {
			case b.Type == "tool_use":
				toolCall = true
			case b.Type == "text" && strings.TrimSpace(b.Text) != "":
				texts = append(texts, b.Text)
			}
		}
		if toolCall && !endsOnText(blocks) {
			if len(parts) == 0 {
				return ""
			}
			break
		}
		if len(texts) > 0 {
			parts = append([]string{strings.Join(texts, "\n\n")}, parts...)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

// endsOnText reports whether the last content block is text.
func endsOnText(blocks []struct {
	Type string `json:"type"`
	Text string `json:"text"`
},
) bool {
	return len(blocks) > 0 && blocks[len(blocks)-1].Type == "text"
}
