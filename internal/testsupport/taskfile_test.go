package testsupport_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	needsDatabase = regexp.MustCompile(`testsupport\.(NewDB|NewDBWith|NewMigratedDB|NewMigratedDBWith|NewDatabaseURL|OpenURL|NewUtenaServer\w*)\(`)
	storeTest     = regexp.MustCompile(`(?m)^func TestStore_`)
	packageToken  = regexp.MustCompile(`\./(?:internal|cmd)/[\w/]+`)
)

func TestTaskfile_EveryPackageThatNeedsADatabaseIsInASuiteThatSetsOne(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../../Taskfile.yml")
	require.NoError(t, err)
	listed := map[string]bool{}
	stores := map[string]bool{}
	for _, line := range strings.Split(string(text), "\n") {
		for _, p := range packageToken.FindAllString(line, -1) {
			p = strings.TrimSuffix(p, "/")
			listed[p] = true
			if strings.HasPrefix(strings.TrimSpace(line), "STORE_PACKAGES:") {
				stores[p] = true
			}
		}
	}

	root := "../.."
	files, err := filepath.Glob(root + "/*/*/*_test.go")
	require.NoError(t, err)
	more, err := filepath.Glob(root + "/cmd/*/*_test.go")
	require.NoError(t, err)
	for _, f := range append(files, more...) {
		body, err := os.ReadFile(f)
		require.NoError(t, err)
		rel, err := filepath.Rel(root, filepath.Dir(f))
		require.NoError(t, err)
		pkg := "./" + filepath.ToSlash(rel)
		if pkg == "./internal/testsupport" {
			continue
		}
		if needsDatabase.Match(body) {
			require.True(t, listed[pkg], "%s builds a database but %s is in no database or integration list in Taskfile.yml, so no suite runs it", f, pkg)
		}
		if needsDatabase.Match(body) && storeTest.Match(body) && pkg != "./internal/database" {
			require.True(t, stores[pkg], "%s has TestStore_ tests but %s is not in STORE_PACKAGES in Taskfile.yml, so Postgres skips them", f, pkg)
		}
	}
}
