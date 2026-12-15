package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const (
	pluginRoot       = "../../plugins/utena"
	teamRoot         = "../../plugins/utena-team"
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
	p, pKeys := loadManifest(t, pluginRoot)
	return m, mKeys, p, pKeys
}

func loadManifest(t *testing.T, root string) (pluginManifest, map[string]json.RawMessage) {
	t.Helper()
	var p pluginManifest
	keys := readJSON(t, filepath.Join(root, ".claude-plugin", "plugin.json"), &p)
	return p, keys
}

// pluginFiles lists the files under root, relative to it, sorted.
func pluginFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, path)
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	return files
}

// teamSkills are the skill folders of the utena-team plugin.
var teamSkills = []string{"designer", "facilitator", "implementer", "lead", "reviewer", "team"}

func TestPlugin_MarketplaceAndManifestAgree(t *testing.T) {
	t.Parallel()

	m, _, _, _ := loadPlugin(t)
	if m.Name == "" || m.Owner.Name == "" {
		t.Errorf("the marketplace needs a name and an owner name: %+v", m)
	}
	if len(m.Plugins) != 2 {
		t.Fatalf("the marketplace lists %d plugins, want 2", len(m.Plugins))
	}
	for i, root := range []string{pluginRoot, teamRoot} {
		entry := m.Plugins[i]
		p, _ := loadManifest(t, root)
		if entry.Name != p.Name {
			t.Errorf("the marketplace entry is %q but plugin.json is %q", entry.Name, p.Name)
		}
		if entry.Source != "./plugins/"+filepath.Base(root) || strings.Contains(entry.Source, "..") {
			t.Errorf("source is %q", entry.Source)
		}
		if info, err := os.Stat(filepath.Join("..", "..", entry.Source)); err != nil || !info.IsDir() {
			t.Errorf("source %q is not a directory: %v", entry.Source, err)
		}
		if p.Description == "" {
			t.Errorf("%s: plugin.json has no description", p.Name)
		}
	}
}

func TestPlugin_VersionIsOnlyInPluginJSON(t *testing.T) {
	t.Parallel()

	_, mKeys, _, _ := loadPlugin(t)
	for _, root := range []string{pluginRoot, teamRoot} {
		if p, _ := loadManifest(t, root); !semver.MatchString(p.Version) {
			t.Errorf("%s: version %q is not MAJOR.MINOR.PATCH", p.Name, p.Version)
		}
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

func TestPlugin_ShipsTheSkillsAndTheBashHook(t *testing.T) {
	t.Parallel()

	_, mKeys, _, _ := loadPlugin(t)
	if strings.Contains(string(mKeys["plugins"]), "hooks") {
		t.Error("the marketplace entry has hooks; they are found in the plugin's hooks/hooks.json")
	}
	if _, err := os.Stat(filepath.Join(teamRoot, "hooks")); !os.IsNotExist(err) {
		t.Errorf("%s has a hooks directory: %v", teamRoot, err)
	}
	team := []string{".claude-plugin/plugin.json"}
	for _, s := range teamSkills {
		team = append(team, "skills/"+s+"/SKILL.md")
	}
	for root, want := range map[string][]string{
		pluginRoot: {".claude-plugin/plugin.json", "hooks/hooks.json", "skills/agents/SKILL.md", "skills/guide/SKILL.md", "skills/work/SKILL.md"},
		teamRoot:   team,
	} {
		if _, keys := loadManifest(t, root); keys["hooks"] != nil {
			t.Errorf("%s: plugin.json has a hooks key", root)
		}
		equal(t, want, pluginFiles(t, root))
	}
}

func TestTeamPlugin_SkillsNameNoUtenaCommand(t *testing.T) {
	t.Parallel()

	root := skillRoot()
	for _, s := range teamSkills {
		text := readText(t, filepath.Join(teamRoot, "skills", s, "SKILL.md"))
		front := frontmatter(t, text)
		equal(t, s, front["name"])
		if description := front["description"]; description == "" || len(description) > descriptionLimit {
			t.Errorf("%s: the description is %d characters, the limit is %d", s, len(description), descriptionLimit)
		}
		for _, ref := range guideRefs(root, text) {
			t.Errorf("%s: names the utena command %q; the team skills name none", s, ref.span)
		}
		for _, path := range commandPaths(root) {
			if strings.Contains(text, path) {
				t.Errorf("%s: names the utena command %q; the team skills name none", s, path)
			}
		}
	}
}

// commandPaths are the paths of root's commands below their group, such as "work take", without "utena".
func commandPaths(root *cobra.Command) []string {
	var paths []string
	for _, c := range root.Commands() {
		for _, sub := range c.Commands() {
			paths = append(paths, c.Name()+" "+sub.Name())
		}
	}
	return paths
}

func TestPlugin_EachSkillHasADescriptionWithinTheLimit(t *testing.T) {
	t.Parallel()

	for _, s := range skills {
		front := frontmatter(t, readText(t, filepath.Join(pluginRoot, "skills", s.dir, "SKILL.md")))
		equal(t, s.dir, front["name"])
		if description := front["description"]; description == "" || len(description) > descriptionLimit {
			t.Errorf("%s: the description is %d characters, the limit is %d", s.dir, len(description), descriptionLimit)
		}
	}
}

func TestPlugin_MatchesTheGolden(t *testing.T) {
	t.Parallel()

	_, _, p, _ := loadPlugin(t)
	var b strings.Builder
	b.WriteString("version: " + p.Version + "\n")
	rels := []string{"plugins/utena/.claude-plugin/plugin.json", "plugins/utena/hooks/hooks.json", "plugins/utena/skills/guide/SKILL.md", "plugins/utena/skills/work/SKILL.md", "plugins/utena/skills/agents/SKILL.md", ".claude-plugin/marketplace.json", "plugins/utena-team/.claude-plugin/plugin.json"}
	for _, s := range teamSkills {
		rels = append(rels, "plugins/utena-team/skills/"+s+"/SKILL.md")
	}
	for _, rel := range rels {
		b.WriteString("\n=== " + rel + "\n")
		b.WriteString(readText(t, filepath.Join("..", "..", filepath.FromSlash(rel))))
	}
	golden := readText(t, filepath.Join("testdata", "plugin.golden"))
	if golden != b.String() {
		t.Errorf("the plugin files changed: update testdata/plugin.golden, and raise the version in plugin.json (now %s) so installed copies update\n--- golden\n%s\n--- now\n%s", p.Version, golden, b.String())
	}
}

func TestPlugin_BashHookNamesRealCommands(t *testing.T) {
	t.Parallel()

	var file struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Type      string `json:"type"`
				Command   string `json:"command"`
				If        string `json:"if"`
				Timeout   int    `json:"timeout"`
				OnFailure string `json:"onFailure"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	readJSON(t, filepath.Join(pluginRoot, "hooks", "hooks.json"), &file)
	groups := file.Hooks["PreToolUse"]
	if len(file.Hooks) != 1 || len(groups) != 1 || groups[0].Matcher != "Bash" {
		t.Fatalf("want one PreToolUse group matching Bash, got %+v", file.Hooks)
	}
	root := skillRoot()
	var ifs []string
	for _, h := range groups[0].Hooks {
		equal(t, "command", h.Type)
		equal(t, 10, h.Timeout)
		equal(t, "continue", h.OnFailure)
		words := strings.Fields(h.Command)
		if words[0] != "utena" {
			t.Fatalf("the hook runs %q, not utena", h.Command)
		}
		// The command exists and is the hidden one that reads the hook input.
		found, _, err := root.Find(words[1:])
		if err != nil || found.CommandPath() != "utena hook bash" || !found.Parent().Hidden {
			t.Errorf("%q is not the hidden command utena hook bash: %v", h.Command, err)
		}
		pattern, ok := strings.CutPrefix(h.If, "Bash(")
		pattern, ok2 := strings.CutSuffix(pattern, " *)")
		if !ok || !ok2 {
			t.Fatalf("if %q is not Bash(COMMAND *)", h.If)
		}
		target, _, err := root.Find(strings.Fields(pattern)[1:])
		if err != nil || target.CommandPath() != pattern {
			t.Errorf("if %q names no real command: %v", h.If, err)
		}
		ifs = append(ifs, pattern)
	}
	equal(t, []string{"utena agent new", "utena agent send"}, ifs)
}
