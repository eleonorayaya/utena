package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	EnvTheme      = "UTENA_THEME"
	themeFileName = "theme.json"
	themeMaxBytes = 64 << 10
)

// ThemeTokens are the names a theme file may set. "selection" is the legacy token of the old TUI's palette;
// "bg-selected" is the new TUI's selection role (theme.RoleBgSelected). They are separate tokens, and neither
// falls back to the other.
var ThemeTokens = []string{
	"accent", "accent_alt", "text", "muted", "faint", "border", "selection", "bar", "on_accent",
	"wait", "blocked", "working", "ok", "done", "error",
	"pill_wait", "pill_blocked", "pill_working", "pill_ok", "pill_accent",
	// The roles of the new TUI (internal/tui).
	"bg", "bg-raised", "text-strong", "text-secondary", "text-muted", "text-faint",
	"brand", "on-brand", "needs", "new", "mark", "progress", "sentback", "external",
	"link", "code", "heading", "added", "removed", "modified", "on-error", "cursor",
	"line-number", "syn-string", "syn-number", "syn-type", "diff-hunk", "bg-selected",
}

type ThemeColor struct {
	Light string
	Dark  string
}

type Theme struct {
	Name   string
	Base   string
	Tokens map[string]ThemeColor
}

type themeFile struct {
	Name   string                     `json:"name"`
	Base   string                     `json:"base"`
	Tokens map[string]json.RawMessage `json:"tokens"`
}

func ThemePath(lookup func(string) (string, bool), userConfigDir func() (string, error)) (string, error) {
	if p, ok := lookup(EnvTheme); ok && p != "" {
		return p, nil
	}
	configPath, err := Path(lookup, userConfigDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(configPath), themeFileName), nil
}

func LoadTheme(path string) (Theme, string) {
	name := filepath.Base(path)
	data, err := readThemeFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Theme{}, ""
	}
	if err != nil {
		return Theme{}, themeWarning(name, err.Error())
	}
	var file themeFile
	if err := json.Unmarshal(data, &file); err != nil {
		return Theme{}, themeWarning(name, "not valid theme JSON ("+err.Error()+")")
	}
	switch file.Base {
	case "", "auto", "dark", "light":
	default:
		return Theme{}, themeWarning(name, fmt.Sprintf("unknown base %q", file.Base))
	}
	theme := Theme{Name: file.Name, Base: file.Base, Tokens: map[string]ThemeColor{}}
	ignored := 0
	for token, raw := range file.Tokens {
		if !knownThemeToken(token) {
			ignored++
			continue
		}
		color, bad := parseThemeColor(raw)
		ignored += bad
		if color != (ThemeColor{}) {
			theme.Tokens[token] = color
		}
	}
	if ignored > 0 {
		return theme, fmt.Sprintf("%s: %d values ignored", name, ignored)
	}
	return theme, ""
}

func themeWarning(name, reason string) string {
	return fmt.Sprintf("%s: %s; using the default theme", name, reason)
}

func readThemeFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, fmt.Errorf("cannot read it (%w)", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, themeMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read it (%w)", err)
	}
	if len(data) > themeMaxBytes {
		return nil, fmt.Errorf("larger than %d KiB", themeMaxBytes>>10)
	}
	return data, nil
}

func knownThemeToken(name string) bool {
	for _, t := range ThemeTokens {
		if t == name {
			return true
		}
	}
	return false
}

func parseThemeColor(raw json.RawMessage) (ThemeColor, int) {
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		c, ok := normalizeHex(single)
		if !ok {
			return ThemeColor{}, 1
		}
		return ThemeColor{Light: c, Dark: c}, 0
	}
	var halves map[string]json.RawMessage
	if err := json.Unmarshal(raw, &halves); err != nil {
		return ThemeColor{}, 1
	}
	var out ThemeColor
	bad := 0
	for key, value := range halves {
		var text string
		c, ok := "", false
		if json.Unmarshal(value, &text) == nil {
			c, ok = normalizeHex(text)
		}
		switch {
		case !ok || (key != "light" && key != "dark"):
			bad++
		case key == "light":
			out.Light = c
		default:
			out.Dark = c
		}
	}
	return out, bad
}

func normalizeHex(s string) (string, bool) {
	if !strings.HasPrefix(s, "#") {
		return "", false
	}
	digits := strings.ToLower(s[1:])
	if len(digits) == 3 {
		digits = string([]byte{digits[0], digits[0], digits[1], digits[1], digits[2], digits[2]})
	}
	if len(digits) != 6 {
		return "", false
	}
	for _, c := range digits {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", false
		}
	}
	return "#" + digits, true
}
