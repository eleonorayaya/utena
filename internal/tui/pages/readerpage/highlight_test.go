package readerpage_test

import (
	"strings"
	"testing"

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
			for _, role := range []theme.Role{theme.RoleMark, theme.RoleDone, theme.RoleNeeds, theme.RoleTextFaint, theme.RoleLink, theme.RoleCode} {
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
		for _, role := range []theme.Role{theme.RoleMark, theme.RoleDone, theme.RoleNeeds, theme.RoleLink} {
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

func TestHighlightedMarkdownGolden(t *testing.T) {
	r, _ := openIn(t, tuitest.Theme(), 80, 40, "doc.md", tuitest.Version{Name: "doc.md", Body: highlighted})
	tuitest.Golden(t, "highlight", &tuitest.Host{Theme: tuitest.Theme(), Draw: func(*theme.Theme) string { return r.page.View() }})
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

func TestFencesInListsAndQuotesHighlight(t *testing.T) {
	th := theme.New(config.Theme{}, false, false)
	for name, body := range map[string]string{
		"braces":   "```{.go}\npackage main\n```\n",
		"list":     "- item\n\n  ```go\n  package main\n  ```\n",
		"quote":    "> ```go\n> package main\n> ```\n",
		"numbered": "1. item\n\n   ```go\n   package main\n   ```\n",
	} {
		t.Run(name, func(t *testing.T) {
			assert.Contains(t, shown(t, th, body), sgr(th, theme.RoleMark))
		})
	}
	got := shown(t, th, "- item\n\n  ```\n  package main\n  ```\n")
	assert.NotContains(t, got, sgr(th, theme.RoleMark))
}

func TestIndentedFenceInsideACodeBlockDoesNotCloseIt(t *testing.T) {
	th := theme.New(config.Theme{}, false, false)
	got := shown(t, th, "```md\n    ```\n```\n\nafter the block `inline`\n\n```go\npackage main\n```\n")
	assert.Contains(t, got, sgr(th, theme.RoleMark), "the later go fence still highlights")
	assert.Contains(t, got, "after the block")
	assert.Contains(t, got, sgr(th, theme.RoleCode)+";48", "text after the block is a paragraph with inline code")
}
