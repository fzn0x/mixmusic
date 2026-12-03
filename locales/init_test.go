package locales

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoMessageAsGoStarts keeps MixMusic's code from saying a message as
// Go starts, in a package's variables or its init: the language of a
// message asks MyGo's App for the locale, which on a phone makes App's
// backend before the host has started Go, and so without the host. The
// app then never opens on a phone, and the desktops' tests can't tell.
// Keep the message's function instead, as wordedLater takes it.
func TestNoMessageAsGoStarts(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch name := d.Name(); {
			case path == "..":
			case strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata" || name == "build" || name == "site":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		// says reports the calls of a message in n, but those in the
		// functions it makes, which run later.
		says := func(n ast.Node) {
			ast.Inspect(n, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.FuncLit:
					return false
				case *ast.CallExpr:
					if sel, ok := n.Fun.(*ast.SelectorExpr); ok {
						if x, ok := sel.X.(*ast.Ident); ok && x.Name == "locales" {
							t.Errorf("%s: locales.%s is said as Go starts: keep the function, locales.%[2]s",
								fset.Position(n.Pos()), sel.Sel.Name)
						}
					}
				}
				return true
			})
		}
		for _, decl := range f.Decls {
			switch decl := decl.(type) {
			case *ast.GenDecl:
				if decl.Tok == token.VAR {
					says(decl)
				}
			case *ast.FuncDecl:
				if decl.Recv == nil && decl.Name.Name == "init" {
					says(decl.Body)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
