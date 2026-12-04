package workspace_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/eleonorayaya/utena/internal/workspace"
)

func (e *trustEnv) fixture() checkoutFixture { return checkoutFixture{t: e.t, home: e.home} }

func (e *trustEnv) trusted() []string {
	e.t.Helper()
	var parsed struct {
		Projects map[string]struct {
			Accepted bool `json:"hasTrustDialogAccepted"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(e.read()), &parsed); err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for path, project := range parsed.Projects {
		if project.Accepted && strings.HasPrefix(path, e.home) {
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

func TestTrustScript_ALinkedCheckoutAlsoTrustsItsBareRepoOnceAndLeavesTheFileAloneAfter(t *testing.T) {
	t.Parallel()
	e := newTrustEnv(t, sampleFile)
	utena := e.utena()
	bare := e.fixture().bare("api")
	e.fixture().worktree("demo", "api", "api")

	assert.Equal(t, 0, e.run())
	assert.Equal(t, []string{utena, bare}, e.trusted())
	first := e.read()

	assert.Equal(t, 0, e.run())
	assert.Equal(t, first, e.read())
}

func TestTrustScript_TheSameRepoInTwoWorkspacesIsOneRecord(t *testing.T) {
	t.Parallel()
	e := newTrustEnv(t, sampleFile)
	utena := e.utena()
	bare := e.fixture().bare("api")
	e.fixture().worktree("demo", "api", "api")
	e.fixture().worktree("other", "api", "api")

	assert.Equal(t, 0, e.run())
	first := e.read()
	e.ws = "other"
	assert.Equal(t, 0, e.run())

	assert.Equal(t, []string{utena, bare}, e.trusted())
	assert.Equal(t, first, e.read())
}

func TestTrustScript_OnlyAnUnambiguousLinkedWorktreeIsPicked(t *testing.T) {
	t.Parallel()
	cases := map[string]func(f checkoutFixture){
		"no checkout":            func(checkoutFixture) {},
		"a docs folder only":     func(f checkoutFixture) { f.dir("demo", "docs") },
		"a user-made clone only": func(f checkoutFixture) { f.clone("demo", "mine") },
		"two worktrees": func(f checkoutFixture) {
			f.worktree("demo", "api", "api")
			f.worktree("demo", "web", "web")
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newTrustEnv(t, sampleFile)
			utena := e.utena()
			setup(e.fixture())

			assert.Equal(t, 0, e.run())
			assert.Equal(t, []string{utena}, e.trusted())
		})
	}
}

func TestTrustScript_AGitDirectoryThatCannotBeResolvedLeavesOnlyTheParentRecord(t *testing.T) {
	t.Parallel()
	e := newTrustEnv(t, sampleFile)
	utena := e.utena()
	checkout := e.fixture().worktree("demo", "api", "api")
	if err := os.RemoveAll(filepath.Join(e.fixture().bare("api"), "worktrees")); err != nil {
		t.Fatal(err)
	}

	assert.Equal(t, 0, e.run())
	assert.Equal(t, []string{utena}, e.trusted())
	assert.NotContains(t, e.read(), checkout)
}

func TestTrustScript_ExitsStayTheScriptsOwnWithACheckoutPresent(t *testing.T) {
	t.Parallel()
	e := newTrustEnv(t, "")
	e.utena()
	e.fixture().worktree("demo", "api", "api")
	assert.Equal(t, 20, e.run())

	e = newTrustEnv(t, sampleFile)
	assert.Equal(t, 8, e.run())
}

func TestTrustScript_TheMarkerIsReplacedByTheSharedPickRule(t *testing.T) {
	t.Parallel()
	assert.NotContains(t, workspace.TrustScript, "#claudeDir")
	assert.Contains(t, workspace.TrustScript, `[ -f "${d}.git" ]`)
}
