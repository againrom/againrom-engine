package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
)

// CheckGameFilesRows parses path and reports whether the firstGameFiles and
// secondGameFiles literals each name every field of the gameFiles struct with
// no duplicate or unknown key.
func CheckGameFilesRows(path string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var fields []string
	rows := map[string]*ast.CompositeLit{}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			switch sp := spec.(type) {
			case *ast.TypeSpec:
				if st, ok := sp.Type.(*ast.StructType); ok && sp.Name.Name == "gameFiles" {
					for _, field := range st.Fields.List {
						for _, name := range field.Names {
							fields = append(fields, name.Name)
						}
					}
				}
			case *ast.ValueSpec:
				for i, name := range sp.Names {
					if name.Name != "firstGameFiles" && name.Name != "secondGameFiles" || i >= len(sp.Values) {
						continue
					}
					if lit, ok := sp.Values[i].(*ast.CompositeLit); ok {
						rows[name.Name] = lit
					}
				}
			}
		}
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("%s: no gameFiles struct fields found", path)
	}
	want := map[string]bool{}
	for _, field := range fields {
		want[field] = true
	}
	var out []string
	for _, rowName := range []string{"firstGameFiles", "secondGameFiles"} {
		lit := rows[rowName]
		if lit == nil {
			return nil, fmt.Errorf("%s: %s is missing", path, rowName)
		}
		named := map[string]int{}
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				out = append(out, fmt.Sprintf("%s:%d: %s has an unkeyed element", path, fset.Position(elt.Pos()).Line, rowName))
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				out = append(out, fmt.Sprintf("%s:%d: %s has a non-identifier key", path, fset.Position(kv.Pos()).Line, rowName))
				continue
			}
			named[key.Name]++
			if !want[key.Name] {
				out = append(out, fmt.Sprintf("%s:%d: %s names unknown field %s", path, fset.Position(kv.Pos()).Line, rowName, key.Name))
			}
		}
		for _, field := range fields {
			switch named[field] {
			case 0:
				out = append(out, fmt.Sprintf("%s:%d: %s does not name %s", path, fset.Position(lit.Pos()).Line, rowName, field))
			case 1:
			default:
				out = append(out, fmt.Sprintf("%s:%d: %s names %s %d times", path, fset.Position(lit.Pos()).Line, rowName, field, named[field]))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}
