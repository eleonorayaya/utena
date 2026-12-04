package workspace

import (
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"github.com/eleonorayaya/utena/internal/rex"
)

const claudeDir = `w="$HOME/utena/workspaces/$1"; r=; for d in "$w"/*/; do [ -f "${d}.git" ] && { [ -n "$r" ] && { r=; break; }; r=$d; }; done`

// rexGuard puts a `rex` that refuses ahead of the real one on the agent's PATH and
// hands the real one to utena as UTENA_REX. $ur is the workspace root. It runs before
// the first program so a resume and a park wake keep it. When the only rex on PATH is
// the stub itself and UTENA_REX is unset, nothing is found and the agent gets the
// no-guard line: that is deliberate, capturing the stub would make every utena call exit 97.
// The 97 is the norex guard's exit code (internal/norex), written here too.
const rexGuard = `{ x=${UTENA_REX:-$(command -v rex)}; [ -n "$x" ] && grep -q utena-agent-rex-stub "$x" 2>/dev/null && x=; if [ -n "$x" ]; then { mkdir -p "$ur/.utena/bin" && t=$ur/.utena/bin/rex.$$ && printf '%s\n' '#!/bin/sh' '# utena-agent-rex-stub' "echo 'utena: this agent must not run the real rex by accident; if the brief says to, run \"\$UTENA_REX\"' >&2" 'exit 97' >"$t" && chmod 755 "$t" && mv "$t" "$ur/.utena/bin/rex" && export UTENA_REX=$x PATH="$ur/.utena/bin:$PATH"; } || echo 'utena: could not write the rex stub; this agent has no guard' >&2; else echo 'utena: rex not found; this agent has no guard' >&2; fi; true; }`

const claudeAddDir = `${r:+--add-dir "$w"}`

const claudeBin = `claude --settings '{"tui":"default"}'`

const claudeParkFuncs = `rc() { q=$1; shift; ` + claudeBin + ` "$@" ` + claudeAddDir + ` --resume "$i" ${q:+-- "$q"}; c=$?; [ "$c" -eq 0 ] || [ -f "$f" ] || { ` + claudeBin + ` "$@" ` + claudeAddDir + ` --session-id "$i" ${q:+-- "$q"}; c=$?; }; }; pw() { m=$(wc -l <"$f"); m=$((m-1)); set --; k=0; { while [ "$k" -lt "$m" ]; do IFS= read -r l; set -- "$@" "$l"; k=$((k+1)); done; IFS= read -r wp; } <"$f"; printf 'parked %s: waiting for: %s\n' "$UTENA_AGENT" "$*"; while :; do utena work watch --once "$@"; s=$?; case $s in 0) break ;; 4) sleep 30 ;; *) wp="park: work watch exited $s; the condition was not met. $wp"; break ;; esac; done; rm -f "$f"; }; `

const claudeParkLoop = `while [ -f "$f" ]; do pw; rc "$wp" "$@"; done; exit "$c"`

const claudeScript = claudeDir + `; cd "${r:-$w}" && export UTENA_WORKSPACE=$1 UTENA_AGENT=$2 && ur=$w && ` + rexGuard + ` && f=$w/.utena/park/$2 && rm -f "$f" && p=$3 && i=$4 && shift 4 && { ` + claudeParkFuncs + `` + claudeBin + ` ` + claudeAddDir + ` --session-id "$i" "$@" ${p:+-- "$p"}; c=$?; ` + claudeParkLoop + `; }`

const claudeResumeScript = claudeDir + `; cd "${r:-$w}" || exit 1; export UTENA_WORKSPACE=$1 UTENA_AGENT=$2; ur=$w; ` + rexGuard + `; f=$w/.utena/park/$2; rm -f "$f"; i=$3; shift 3; ` + claudeParkFuncs + `rc "" "$@"; ` + claudeParkLoop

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
var trustFile string

var TrustScript = strings.Replace(trustFile, "#claudeDir", claudeDir, 1)

//go:embed trust.pl
var TrustProgram string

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
	return claudeScript, append([]string{ws, name, prompt, id}, claudeOptionArgs(opts)...)
}

func (Claude) Resume(ws, name, id string, opts LaunchOptions) (string, []string) {
	return claudeResumeScript, append([]string{ws, name, id}, claudeOptionArgs(opts)...)
}

func (Claude) CheckOptions(LaunchOptions) error {
	return nil
}

func (Claude) Prepare(ctx context.Context, client *rex.Client, target rex.Target, ws string) error {
	err := client.RunScript(ctx, target, TrustScript, []string{TrustProgram, ws})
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
