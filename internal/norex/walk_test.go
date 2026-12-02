package norex_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	rexImport = "github.com/eleonorayaya/utena/internal/rex"
	bdImport  = "github.com/eleonorayaya/utena/internal/bd"
)

// TestEveryPackageThatMeetsRexOrBdIsGuarded fails for a package whose tests
// import internal/rex or internal/bd or call NewExec, unless one of its
// TestMain functions calls norex.Run. It also fails a test file that gives
// rex's NewExec a string literal, or bd's NewExec a literal starting with "/".
func TestEveryPackageThatMeetsRexOrBdIsGuarded(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	problems, err := scan(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
}

func TestScan_FlagsAnUnguardedPackageImportingBd(t *testing.T) {
	root := writeTree(t, map[string]string{"a/a_test.go": `package a_test

import _ "` + "" + bdImport + "" + `"
`})
	problems, err := scan(root)
	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "no TestMain calls norex.Run")
}

func TestScan_AcceptsAGuardedPackage(t *testing.T) {
	root := writeTree(t, map[string]string{
		"a/a_test.go":    "package a_test\n\nimport _ \"" + bdImport + "\"\n",
		"a/main_test.go": "package a_test\n\nfunc TestMain(m *testing.M) { os.Exit(norex.Run(m)) }\n",
	})
	problems, err := scan(root)
	require.NoError(t, err)
	assert.Empty(t, problems)
}

func TestScan_BdNewExecLiterals(t *testing.T) {
	guard := "package a_test\n\nfunc TestMain(m *testing.M) { os.Exit(norex.Run(m)) }\n"
	tests := map[string]struct {
		call string
		bad  bool
	}{
		"absolute path":  {`bd.NewExec("/opt/homebrew/bin/bd", w, nil)`, true},
		"absolute, bare": {`NewExec("/usr/bin/bd", w, nil)`, true},
		"empty":          {`bd.NewExec("", w, nil)`, false},
		"bare name":      {`bd.NewExec("bd", w, nil)`, false},
		"relative":       {`bd.NewExec("./bd", w, nil)`, false},
		"a variable":     {`bd.NewExec(shim.Path(), w, nil)`, false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			pkg := "bd_test"
			root := writeTree(t, map[string]string{
				"a/main_test.go": guard,
				"a/a_test.go":    "package " + pkg + "\n\nfunc TestX(t *testing.T) { _, _ = " + tc.call + " }\n",
			})
			problems, err := scan(root)
			require.NoError(t, err)
			if tc.bad {
				require.Len(t, problems, 1)
				assert.Contains(t, problems[0], "starts with /")
			} else {
				assert.Empty(t, problems)
			}
		})
	}
}

func TestScan_RexNewExecStillRefusesAnyLiteral(t *testing.T) {
	root := writeTree(t, map[string]string{
		"a/main_test.go": "package a_test\n\nfunc TestMain(m *testing.M) { os.Exit(norex.Run(m)) }\n",
		"a/a_test.go":    "package a_test\n\nfunc TestX(t *testing.T) { _ = rex.NewExec(\"rex\") }\n",
	})
	problems, err := scan(root)
	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "string literal")
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	return root
}

// scan returns one message per problem found in the test files under root.
func scan(root string) ([]string, error) {
	type pkg struct{ touches, guarded bool }
	pkgs := map[string]*pkg{}
	var problems []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); path != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor" || name == "out") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		dir := filepath.Dir(path)
		p := pkgs[dir]
		if p == nil {
			p = &pkg{}
			pkgs[dir] = p
		}
		rel, _ := filepath.Rel(root, path)
		for _, imp := range f.Imports {
			if v, _ := strconv.Unquote(imp.Path.Value); v == rexImport || v == bdImport {
				p.touches = true
			}
		}
		own := strings.TrimSuffix(f.Name.Name, "_test")
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Recv == nil && n.Name.Name == "TestMain" && n.Body != nil && callsNorexRun(n.Body) {
					p.guarded = true
				}
			case *ast.CallExpr:
				pkgName, ok := newExecOf(n.Fun, own)
				if !ok {
					return true
				}
				p.touches = true
				for _, arg := range n.Args {
					lit, ok := arg.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					if pkgName == "bd" {
						if v, _ := strconv.Unquote(lit.Value); strings.HasPrefix(v, "/") {
							problems = append(problems, rel+": bd.NewExec is given a string literal that starts with /; use a shim from bd.NewShim")
						}
						continue
					}
					problems = append(problems, rel+": NewExec is given a string literal; use FakeRunner, or a script in t.TempDir()")
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	for dir, p := range pkgs {
		if p.touches && !p.guarded {
			rel, _ := filepath.Rel(root, dir)
			problems = append(problems, rel+": tests use internal/rex or internal/bd, but no TestMain calls norex.Run")
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// newExecOf reports whether fun is a call of rex's or bd's NewExec, and which.
// A bare NewExec belongs to the package the file is in.
func newExecOf(fun ast.Expr, own string) (string, bool) {
	switch f := fun.(type) {
	case *ast.SelectorExpr:
		if f.Sel.Name != "NewExec" {
			return "", false
		}
		if id, ok := f.X.(*ast.Ident); ok && id.Name == "bd" {
			return "bd", true
		}
		return "rex", true
	case *ast.Ident:
		if f.Name != "NewExec" {
			return "", false
		}
		if own == "bd" {
			return "bd", true
		}
		return "rex", true
	}
	return "", false
}

func callsNorexRun(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Run" {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "norex" {
					found = true
				}
			}
		}
		return !found
	})
	return found
}
