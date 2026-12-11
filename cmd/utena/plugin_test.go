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

func TestPlugin_ShipsOnlyTheSkillAndNoHook(t *testing.T) {
	t.Parallel()

	_, mKeys, _, _ := loadPlugin(t)
	if strings.Contains(string(mKeys["plugins"]), "hooks") {
		t.Error("the marketplace entry has hooks")
	}
	team := []string{".claude-plugin/plugin.json"}
	for _, s := range teamSkills {
		team = append(team, "skills/"+s+"/SKILL.md")
	}
	for root, want := range map[string][]string{
		pluginRoot: {".claude-plugin/plugin.json", "skills/agents/SKILL.md", "skills/guide/SKILL.md", "skills/work/SKILL.md"},
		teamRoot:   team,
	} {
		if _, err := os.Stat(filepath.Join(root, "hooks")); !os.IsNotExist(err) {
			t.Errorf("%s has a hooks directory: %v", root, err)
		}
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

func TestPlugin_EachSkillSaysWhenAndPointsOnlyAtItsSkillShow(t *testing.T) {
	t.Parallel()

	for _, s := range skills {
		text := readText(t, filepath.Join(pluginRoot, "skills", s.plugin, "SKILL.md"))
		equal(t, pluginSkill(s), text, "the plugin file and the table must agree: "+s.plugin)
		front := frontmatter(t, text)
		equal(t, s.plugin, front["name"])
		description := front["description"]
		if description == "" || len(description) > descriptionLimit {
			t.Errorf("%s: the description is %d characters, the limit is %d", s.plugin, len(description), descriptionLimit)
		}
		equal(t, frontmatter(t, skillStub(s))["description"], description, "the plugin's description and the stub's must be one string")

		refs := guideRefs(skillRoot(), text)
		if len(refs) == 0 {
			t.Fatalf("%s: the skill names no utena command", s.plugin)
		}
		for _, ref := range refs {
			if ref.span != s.command() || ref.cmd == nil || ref.cmd.CommandPath() != "utena skill show" {
				t.Errorf("%s: %q is not exactly %s", s.plugin, ref.span, s.command())
			}
		}
	}
}

func TestPlugin_MatchesTheGolden(t *testing.T) {
	t.Parallel()

	_, _, p, _ := loadPlugin(t)
	var b strings.Builder
	b.WriteString("version: " + p.Version + "\n")
	rels := []string{"plugins/utena/.claude-plugin/plugin.json", "plugins/utena/skills/guide/SKILL.md", "plugins/utena/skills/work/SKILL.md", "plugins/utena/skills/agents/SKILL.md", ".claude-plugin/marketplace.json", "plugins/utena-team/.claude-plugin/plugin.json"}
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
