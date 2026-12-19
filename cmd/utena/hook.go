package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
)

const envClaudeEnvFile = "CLAUDE_ENV_FILE"

// newHook is the hidden group the harnesses call, not a person or an agent. A hook never fails the
// harness: every command exits 0, and says on stderr what it could not do.
func newHook(stderr io.Writer, env environment) *cobra.Command {
	group := &cobra.Command{
		Use:    "hook",
		Short:  "Commands the agent harnesses call",
		Hidden: true,
		Args:   cobra.NoArgs,
		Run:    func(cmd *cobra.Command, _ []string) { _ = cmd.Help() },
	}
	group.AddCommand(&cobra.Command{
		Use:   "session-start",
		Short: "Claude Code SessionStart hook: write UTENA_AGENT_TOKEN to CLAUDE_ENV_FILE for the session in the hook input",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			hookSessionStart(cmd.Context(), stderr, env)
			return nil
		},
	}, &cobra.Command{
		Use:   "bash",
		Short: "Claude Code PreToolUse hook: run agent new (with a PROMPT) and agent send calls as background commands",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			hookBash(env.stdin, cmd.OutOrStdout())
		},
	}, &cobra.Command{
		Use:   "token SESSION_ID",
		Short: "Print the token of the agent that holds SESSION_ID (OpenCode plugin)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if token, ok := hookToken(cmd.Context(), stderr, env, args[0]); ok {
				printf(cmd.OutOrStdout(), "%s\n", token)
			}
			return nil
		},
	})
	return group
}

// hookToken asks the server for the token of the agent that holds sessionID. It says why on stderr when there is none.
func hookToken(ctx context.Context, stderr io.Writer, env environment, sessionID string) (string, bool) {
	conn, err := loadUtena(env)
	if err != nil {
		printf(stderr, "utena: hook: %v\n", err)
		return "", false
	}
	out, err := conn.api.AgentToken(ctx, sessionID)
	switch {
	case notFound(err):
		printf(stderr, "utena: hook: session %s is not an agent's\n", sessionID)
		return "", false
	case err != nil:
		printf(stderr, "utena: hook: %v\n", err)
		return "", false
	}
	return out.Token, true
}

// hookSessionStart reads the hook input on stdin. The session id comes from there, never from the environment:
// a command run by the agent could set CLAUDE_CODE_SESSION_ID to another value.
func hookSessionStart(ctx context.Context, stderr io.Writer, env environment) {
	var in struct {
		SessionID string `json:"session_id"`
	}
	if env.stdin == nil {
		printf(stderr, "utena: hook: no hook input\n")
		return
	}
	if err := json.NewDecoder(io.LimitReader(env.stdin, 1<<20)).Decode(&in); err != nil || in.SessionID == "" {
		printf(stderr, "utena: hook: the hook input has no session_id\n")
		return
	}
	file := env.lookupValue(envClaudeEnvFile)
	if file == "" {
		printf(stderr, "utena: hook: %s is not set\n", envClaudeEnvFile)
		return
	}
	token, ok := hookToken(ctx, stderr, env, in.SessionID)
	if !ok {
		return
	}
	if err := appendEnvFile(file, fmt.Sprintf("export %s='%s'\n", envToken, token)); err != nil {
		printf(stderr, "utena: hook: %v\n", err)
	}
}

func appendEnvFile(path, text string) (err error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if _, err := f.WriteString(text); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
