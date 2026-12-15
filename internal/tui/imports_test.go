package tui

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const tuiPath = "github.com/eleonorayaya/utena/internal/tui"

// importRules is who may import whom among the packages under internal/tui (docs: "Who may import whom").
// A package missing here has no rule yet.
var importRules = map[string][]string{
	"theme":  {},
	"keymap": {},
	"layout": {},
	"format": {},
	"common": {"theme", "keymap"},
}

func TestPackagesImportOnlyWhatTheRulesAllow(t *testing.T) {
	for pkg, allowed := range importRules {
		err := filepath.WalkDir(pkg, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			require.NoError(t, err)
			for _, imp := range f.Imports {
				p, err := strconv.Unquote(imp.Path.Value)
				require.NoError(t, err)
				rest, ok := strings.CutPrefix(p, tuiPath)
				if !ok {
					continue
				}
				name := strings.TrimPrefix(rest, "/")
				if strings.HasSuffix(path, "_test.go") && name == pkg {
					continue
				}
				assert.Contains(t, allowed, name, "%s imports %s", path, p)
			}
			return nil
		})
		require.NoError(t, err)
	}
}
