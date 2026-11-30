package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryMapEntryFillerNamesEveryField states that each production literal of
// the game package's mapEntry names every field of the struct, so a filler
// states each entry field as data and no entry step tests for a missing one.
func TestEveryMapEntryFillerNamesEveryField(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "pkg", "game", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed []*ast.File
	var names []string
	var fields []string
	for _, path := range files {
		base := filepath.Base(path)
		if strings.HasSuffix(base, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
		names = append(names, base)
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name.Name != "mapEntry" {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					continue
				}
				for _, fl := range st.Fields.List {
					for _, n := range fl.Names {
						fields = append(fields, n.Name)
					}
				}
			}
		}
	}
	if len(fields) == 0 {
		t.Fatal("no mapEntry struct in pkg/game")
	}
	literals := 0
	for i, f := range parsed {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if id, ok := lit.Type.(*ast.Ident); !ok || id.Name != "mapEntry" {
				return true
			}
			literals++
			named := map[string]bool{}
			for _, el := range lit.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok {
					t.Errorf("%s: a mapEntry literal has an unkeyed element", names[i])
					continue
				}
				if k, ok := kv.Key.(*ast.Ident); ok {
					named[k.Name] = true
				}
			}
			for _, field := range fields {
				if !named[field] {
					t.Errorf("%s: a mapEntry literal does not name %s; every filler states each entry field", names[i], field)
				}
			}
			return true
		})
	}
	if literals < 2 {
		t.Fatalf("found %d mapEntry literals, want the campaign's and the session's", literals)
	}
}
