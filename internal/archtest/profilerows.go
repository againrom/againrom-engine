package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
)

// CheckGameProfileRows parses path and reports whether the two gameProfile
// literals newGameProfile returns name each field of the gameProfile struct
// with no duplicate or unknown key.
func CheckGameProfileRows(path string) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var fields []string
	var rowFn *ast.FuncDecl
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && fn.Name.Name == "newGameProfile" {
			rowFn = fn
		}
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name.Name != "gameProfile" {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				return nil, fmt.Errorf("%s: gameProfile is not a struct", path)
			}
			for _, field := range st.Fields.List {
				for _, name := range field.Names {
					fields = append(fields, name.Name)
				}
			}
		}
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("%s: no gameProfile struct fields found", path)
	}
	if rowFn == nil || rowFn.Body == nil {
		return nil, fmt.Errorf("%s: newGameProfile is missing", path)
	}
	var lits []*ast.CompositeLit
	ast.Inspect(rowFn.Body, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if id, ok := lit.Type.(*ast.Ident); ok && id.Name == "gameProfile" {
			lits = append(lits, lit)
		}
		return true
	})
	if len(lits) != 2 {
		return nil, fmt.Errorf("%s: newGameProfile returns %d gameProfile literals, want 2", path, len(lits))
	}
	want := map[string]bool{}
	for _, field := range fields {
		want[field] = true
	}
	var out []string
	for i, lit := range lits {
		named := map[string]int{}
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				out = append(out, fmt.Sprintf("%s:%d: profile literal %d has an unkeyed element", path, fset.Position(elt.Pos()).Line, i+1))
				continue
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				out = append(out, fmt.Sprintf("%s:%d: profile literal %d has a non-identifier key", path, fset.Position(kv.Pos()).Line, i+1))
				continue
			}
			named[key.Name]++
			if !want[key.Name] {
				out = append(out, fmt.Sprintf("%s:%d: profile literal %d names unknown field %s", path, fset.Position(kv.Pos()).Line, i+1, key.Name))
			}
		}
		for _, field := range fields {
			switch named[field] {
			case 0:
				out = append(out, fmt.Sprintf("%s:%d: profile literal %d does not name %s", path, fset.Position(lit.Pos()).Line, i+1, field))
			case 1:
			default:
				out = append(out, fmt.Sprintf("%s:%d: profile literal %d names %s %d times", path, fset.Position(lit.Pos()).Line, i+1, field, named[field]))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}
