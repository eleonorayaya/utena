package readerpage_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/config"
	"github.com/eleonorayaya/utena/internal/tui/theme"
	"github.com/eleonorayaya/utena/internal/tui/tuitest"
)

const highlighted = "# Code\n\n" +
	"```go\npackage main\n\n// hello\nfunc main() { println(\"hi\", 42) }\n```\n\n" +
	"```sh\necho \"hi\" # greet\n```\n\n" +
	"```json\n{\"a\": [1, true, \"b\"]}\n```\n\n" +
	"```yaml\nname: utena\nitems:\n  - 1\n```\n\n" +
	"Use `inline` code.\n"

func sgr(t *theme.Theme, r theme.Role) string {
	cr, cg, cb, _ := t.Color(r).RGBA()
	return "38;2;" + itoa(cr>>8) + ";" + itoa(cg>>8) + ";" + itoa(cb>>8)
}

func itoa(n uint32) string {
	const digits = "0123456789"
	if n < 10 {
		return digits[n : n+1]
	}
	return itoa(n/10) + digits[n%10:n%10+1]
}

func shown(t *testing.T, th *theme.Theme, body string) string {
	t.Helper()
	r, _ := openIn(t, th, 80, 60, "doc.md", tuitest.Version{Name: "doc.md", Body: body})
	return r.page.View()
}

func TestCodeBlocksAreHighlightedInTheThemesColours(t *testing.T) {
	for name, th := range map[string]*theme.Theme{
		"light": theme.New(config.Theme{}, false, false),
		"dark":  theme.New(config.Theme{}, true, false),
	} {
		t.Run(name, func(t *testing.T) {
			got := shown(t, th, highlighted)
			for _, role := range []theme.Role{theme.RoleMark, theme.RoleSynString, theme.RoleSynNumber, theme.RoleTextFaint, theme.RoleLink, theme.RoleCode} {
				assert.Contains(t, got, sgr(th, role), "role %s", role)
			}
		})
	}
}

func TestHighlightFollowsATokenOverride(t *testing.T) {
	th := theme.New(config.Theme{Tokens: map[string]config.ThemeColor{"mark": {Light: "#010203", Dark: "#010203"}}}, false, false)
	got := shown(t, th, "```go\npackage main\n```\n")
	assert.Contains(t, got, "38;2;1;2;3")
}

func TestUnknownOrMissingLanguageStaysPlain(t *testing.T) {
	th := theme.New(config.Theme{}, false, false)
	for _, fence := range []string{"```\n", "```nosuchlang\n", "~~~\n"} {
		closing := strings.TrimSpace(fence)[:3]
		got := shown(t, th, fence+"package main\nfunc main() { return \"x\" }\n"+closing+"\n")
		require.Contains(t, got, "package main")
		for _, role := range []theme.Role{theme.RoleMark, theme.RoleSynString, theme.RoleSynNumber, theme.RoleLink} {
			assert.NotContains(t, got, sgr(th, role), "fence %q role %s", fence, role)
		}
	}
}

func TestAFenceInsideACodeBlockIsLeftAlone(t *testing.T) {
	got := shown(t, tuitest.PlainTheme(), "````md\n```go\nx := 1\n```\n````\n")
	assert.Contains(t, got, "x := 1")
}

func TestPlainThemeHasNoColour(t *testing.T) {
	assert.NotContains(t, shown(t, tuitest.PlainTheme(), highlighted), "\x1b[38;")
}

func TestTheReaderShowsTheNameVersionAndTheCodeBlocksIndentedWithTheirTextIntact(t *testing.T) {
	r, _ := openIn(t, tuitest.RoleTheme(), 80, 40, "doc.md", tuitest.Version{Name: "doc.md", Body: highlighted})
	right := "v1 of 1  100%"
	want := "doc.md" + strings.Repeat(" ", 80-len("doc.md")-len(right)) + right + "\n\n" +
		"   1  Code\n\n" +
		"   4    package main\n" +
		"   5\n" +
		"   6    // hello\n" +
		"   7    func main() { println(\"hi\", 42) }\n\n" +
		"  11    echo \"hi\" # greet\n\n" +
		"  15    {\"a\": [1, true, \"b\"]}\n\n" +
		"  19    name: utena\n" +
		"  20    items:\n" +
		"  21      - 1\n\n" +
		"  24  Use \xc2\xa0inline\xc2\xa0 code."
	assert.Equal(t, want, tuitest.Trimmed(r.page.View()))
}

func TestMarkdownStyleFollowsTheThemeRoles(t *testing.T) {
	for name, th := range map[string]*theme.Theme{
		"light": theme.New(config.Theme{}, false, false),
		"dark":  theme.New(config.Theme{}, true, false),
	} {
		t.Run(name, func(t *testing.T) {
			got := shown(t, th, "# Title\n\n## Sub\n\nbody text with a [link](https://example.com) and ![alt](https://example.com/a.png).\n")
			for _, role := range []theme.Role{theme.RoleHeading, theme.RoleLink, theme.RoleText, theme.RoleTextFaint} {
				assert.Contains(t, got, sgr(th, role), "role %s", role)
			}
			assert.NotContains(t, got, "48;", "no heading block")
			assert.NotContains(t, got, "38;5;", "no built-in 256-colour")
		})
	}
}

func TestFencesHighlightWhereverTheySit(t *testing.T) {
	th := theme.New(config.Theme{}, false, false)
	const after = "\n\n**after**\n"
	for name, tc := range map[string]struct {
		body      string
		highlight bool
		shows     []string
	}{
		"braces":              {"```{.go}\npackage main\n```" + after, true, nil},
		"list":                {"- item\n\n  ```go\n  package main\n  ```" + after, true, nil},
		"numbered":            {"1. item\n\n   ```go\n   package main\n   ```" + after, true, nil},
		"quote":               {"> ```go\n> package main\n> ```" + after, true, nil},
		"quote in list":       {"- item\n\n  > ```go\n  > package main\n  > ```" + after, true, nil},
		"tildes":              {"~~~go\npackage main\n~~~" + after, true, nil},
		"longer closing":      {"```go\npackage main\n`````" + after, true, nil},
		"unclosed":            {"```go\npackage main\n", true, nil},
		"unclosed no lang":    {"```\nfunc main() {}\n", false, []string{"func main"}},
		"indented fence line": {"```md\n    ```\n```" + after + "\n```go\npackage main\n```\n", true, nil},
		"indented opener":     {"   ```go\npackage main\n      ```\nstill code\n   ```" + after, true, []string{"still code"}},
		"marker line opener":  {"- ```go\n  package main\n  - ```\n  still code\n  ```" + after, true, []string{"still code"}},
		"quote opener":        {"> ```go\n> package main\n> > ```\n> still code\n> ```" + after, true, []string{"still code"}},
		"no language in list": {"- item\n\n  ```\n  package main\n  ```" + after, false, nil},
		"definition list":     {"Term\n: ```go\n  package main\n  ```" + after, true, nil},
		"unknown language":    {"~~~nosuchlang\npackage main\n~~~" + after, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			raw := shown(t, th, tc.body)
			assert.Equal(t, tc.highlight, strings.Contains(raw, sgr(th, theme.RoleMark)))
			got := ansi.Strip(raw)
			assert.NotContains(t, got, "text\n")
			assert.NotContains(t, got, "```text")
			assert.NotContains(t, got, "~~~text")
			for _, s := range tc.shows {
				assert.Contains(t, got, s)
			}
			if strings.Contains(tc.body, "**after**") {
				assert.Contains(t, got, "after")
				assert.NotContains(t, got, "**after**", "the text after the block is a paragraph")
			}
		})
	}
}
