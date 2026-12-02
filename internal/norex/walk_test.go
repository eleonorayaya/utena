package norex_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const rexImport = "github.com/eleonorayaya/utena/internal/rex"

// TestEveryPackageThatMeetsRexIsGuarded fails for a package whose tests import
// internal/rex or call NewExec, unless one of its TestMain functions calls
// norex.Run. It also fails a test file that gives NewExec a string literal.
func TestEveryPackageThatMeetsRexIsGuarded(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	type pkg struct{ touchesRex, guarded bool }
	pkgs := map[string]*pkg{}

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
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
			if v, _ := strconv.Unquote(imp.Path.Value); v == rexImport {
				p.touchesRex = true
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Recv == nil && n.Name.Name == "TestMain" && n.Body != nil && callsNorexRun(n.Body) {
					p.guarded = true
				}
			case *ast.CallExpr:
				if !isNewExec(n.Fun) {
					return true
				}
				p.touchesRex = true
				for _, arg := range n.Args {
					if _, ok := arg.(*ast.BasicLit); ok {
						t.Errorf("%s: NewExec is given a string literal; use FakeRunner, or a script in t.TempDir()", rel)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for dir, p := range pkgs {
		if p.touchesRex && !p.guarded {
			rel, _ := filepath.Rel(root, dir)
			t.Errorf("%s: tests use internal/rex, but no TestMain calls norex.Run", rel)
		}
	}
}

func isNewExec(fun ast.Expr) bool {
	switch f := fun.(type) {
	case *ast.SelectorExpr:
		return f.Sel.Name == "NewExec"
	case *ast.Ident:
		return f.Name == "NewExec"
	}
	return false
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
