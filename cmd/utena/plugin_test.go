package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	pluginRoot       = "../../plugins/utena"
	marketplacePath  = "../../.claude-plugin/marketplace.json"
	descriptionLimit = 1536
)

var semver = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

type pluginManifest struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

type marketplace struct {
	Name  string `json:"name"`
	Owner struct {
		Name string `json:"name"`
	} `json:"owner"`
	Plugins []struct {
		Name   string `json:"name"`
		Source string `json:"source"`
	} `json:"plugins"`
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// readJSON parses the file into into, and returns its top-level keys.
func readJSON(t *testing.T, path string, into any) map[string]json.RawMessage {
	t.Helper()
	data := readText(t, path)
	if err := json.Unmarshal([]byte(data), into); err != nil {
		t.Fatalf("%s does not parse: %v", path, err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal([]byte(data), &keys); err != nil {
		t.Fatal(err)
	}
	return keys
}

// frontmatter returns the top-level "key: value" lines between the first two --- lines.
func frontmatter(t *testing.T, text string) map[string]string {
	t.Helper()
	lines := strings.Split(text, "\n")
	if lines[0] != "---" {
		t.Fatalf("no frontmatter in %q", text)
	}
	out := map[string]string{}
	for _, line := range lines[1:] {
		if line == "---" {
			return out
		}
		if key, value, ok := strings.Cut(line, ": "); ok && !strings.HasPrefix(line, " ") {
			out[key] = value
		}
	}
	t.Fatal("frontmatter is not closed")
	return nil
}

func loadPlugin(t *testing.T) (marketplace, map[string]json.RawMessage, pluginManifest, map[string]json.RawMessage) {
	t.Helper()
	var m marketplace
	mKeys := readJSON(t, marketplacePath, &m)
	var p pluginManifest
	pKeys := readJSON(t, filepath.Join(pluginRoot, ".claude-plugin", "plugin.json"), &p)
	return m, mKeys, p, pKeys
}

func TestPlugin_MarketplaceAndManifestAgree(t *testing.T) {
	t.Parallel()

	m, _, p, _ := loadPlugin(t)
	if m.Name == "" || m.Owner.Name == "" {
		t.Errorf("the marketplace needs a name and an owner name: %+v", m)
	}
	if len(m.Plugins) != 1 {
		t.Fatalf("the marketplace lists %d plugins, want 1", len(m.Plugins))
	}
	entry := m.Plugins[0]
	if entry.Name != p.Name {
		t.Errorf("the marketplace entry is %q but plugin.json is %q", entry.Name, p.Name)
	}
	if entry.Source != "./plugins/utena" || strings.Contains(entry.Source, "..") {
		t.Errorf("source is %q", entry.Source)
	}
	if info, err := os.Stat(filepath.Join("..", "..", entry.Source)); err != nil || !info.IsDir() {
		t.Errorf("source %q is not a directory: %v", entry.Source, err)
	}
	if p.Description == "" {
		t.Error("plugin.json has no description")
	}
}

func TestPlugin_VersionIsOnlyInPluginJSON(t *testing.T) {
	t.Parallel()

	_, mKeys, p, _ := loadPlugin(t)
	if !semver.MatchString(p.Version) {
		t.Errorf("version %q is not MAJOR.MINOR.PATCH", p.Version)
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(mKeys["plugins"], &entries); err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if _, ok := entry["version"]; ok {
			t.Error("the marketplace entry has a version; it belongs in plugin.json only")
		}
	}
	if _, ok := mKeys["version"]; ok {
		t.Error("the marketplace has a version")
	}
}

func TestPlugin_ShipsOnlyTheSkillAndNoHook(t *testing.T) {
	t.Parallel()

	_, mKeys, _, pKeys := loadPlugin(t)
	if _, err := os.Stat(filepath.Join(pluginRoot, "hooks")); !os.IsNotExist(err) {
		t.Errorf("the plugin has a hooks directory: %v", err)
	}
	if _, ok := pKeys["hooks"]; ok {
		t.Error("plugin.json has a hooks key")
	}
	if strings.Contains(string(mKeys["plugins"]), "hooks") {
		t.Error("the marketplace entry has hooks")
	}
	var files []string
	err := filepath.WalkDir(pluginRoot, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(pluginRoot, path)
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	equal(t, []string{".claude-plugin/plugin.json", "skills/guide/SKILL.md"}, files)
}

func TestPlugin_SkillSaysWhenAndPointsOnlyAtSkillShow(t *testing.T) {
	t.Parallel()

	text := readText(t, filepath.Join(pluginRoot, "skills", "guide", "SKILL.md"))
	front := frontmatter(t, text)
	equal(t, "guide", front["name"])
	description := front["description"]
	if description == "" || len(description) > descriptionLimit {
		t.Errorf("the description is %d characters, the limit is %d", len(description), descriptionLimit)
	}
	equal(t, frontmatter(t, skillStub)["description"], description, "the plugin's description and the stub's must be one string")

	refs := guideRefs(skillRoot(), text)
	if len(refs) == 0 {
		t.Fatal("the skill names no utena command")
	}
	for _, ref := range refs {
		if ref.span != "utena skill show" || ref.cmd == nil || ref.cmd.CommandPath() != "utena skill show" || len(ref.rest) != 0 {
			t.Errorf("%q is not exactly utena skill show", ref.span)
		}
	}
}

func TestPlugin_MatchesTheGolden(t *testing.T) {
	t.Parallel()

	_, _, p, _ := loadPlugin(t)
	var b strings.Builder
	b.WriteString("version: " + p.Version + "\n")
	for _, rel := range []string{"plugins/utena/.claude-plugin/plugin.json", "plugins/utena/skills/guide/SKILL.md", ".claude-plugin/marketplace.json"} {
		b.WriteString("\n=== " + rel + "\n")
		b.WriteString(readText(t, filepath.Join("..", "..", filepath.FromSlash(rel))))
	}
	golden := readText(t, filepath.Join("testdata", "plugin.golden"))
	if golden != b.String() {
		t.Errorf("the plugin files changed: update testdata/plugin.golden, and raise the version in plugin.json (now %s) so installed copies update\n--- golden\n%s\n--- now\n%s", p.Version, golden, b.String())
	}
}
