package workspace

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"

	"github.com/eleonorayaya/utena/internal/rex"
)

// The exit codes of settings.sh.
const (
	exitSettingsNoWorkspace = 8
	exitSettingsMerge       = 21
	exitSettingsWrite       = 22
	exitSettingsNoPerl      = 24
)

// SettingsScript writes WORKSPACE/.claude/settings.json on the agent's host: merge.pl over every checkout,
// given the fixed part (SettingsFixed); merge.pl writes a temporary file and renames it over the old one.
//
//go:embed settings.sh
var SettingsScript string

// SettingsFixed is the part of the workspace's settings that utena decides and the host does not
// read: the env vars of every Claude agent and utena's SessionStart hook. merge.pl adds the
// checkouts' settings, the checkouts as additional directories, a rule that denies writing the file
// itself and the tui setting.
func SettingsFixed() string {
	fixed := map[string]any{
		"env": map[string]string{
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC":     "1",
			"DISABLE_TELEMETRY":                            "1",
			"CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD": "1",
		},
		"hooks": map[string]any{
			"SessionStart": []any{map[string]any{
				"hooks": []any{map[string]any{"type": "command", "command": "utena hook session-start"}},
			}},
		},
	}
	data, err := json.Marshal(fixed)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// writeSettings makes WORKSPACE/.claude/settings.json on the host of target. A failure is the
// "settings" step.
func writeSettings(ctx context.Context, client *rex.Client, target rex.Target, ws string) error {
	err := client.RunScript(ctx, target, SettingsScript, []string{MergeProgram, ws, SettingsFixed()})
	if err == nil {
		return nil
	}
	var exitErr *rex.ExitError
	if !errors.As(err, &exitErr) {
		return classifyStep("settings", err)
	}
	messages := map[int]string{
		exitSettingsNoWorkspace: "the workspace was not found on the host",
		exitSettingsMerge:       "the checkouts' settings could not be merged; the file was left as it was",
		exitSettingsWrite:       "could not write the workspace's .claude/settings.json; it was left as it was",
		exitSettingsNoPerl:      "perl with JSON::PP not found on the host",
	}
	if msg, ok := messages[exitErr.Status]; ok {
		return &Error{Code: ExitRex, Err: errors.New("settings: " + msg)}
	}
	return classifyStep("settings", err)
}
