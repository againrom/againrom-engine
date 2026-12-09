package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"testing"
)

// instanceRules are fields that select a rule: every production literal of
// the kind names its own value, and no production code tests the field
// against nil, so no instance's rule is the absence of another's.
var instanceRules = []struct{ pkg, kind, field string }{
	{"againrom/pkg/game", "editRow", "text"},
	{"againrom/pkg/game", "winRowSet", "travel"},
	{"againrom/pkg/mapedit", "playerWords", "number"},
}

func TestEveryInstanceNamesItsRule(t *testing.T) {
	module, err := loadTypeCheckedModule(moduleRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range instanceRules {
		cp := module.Packages[r.pkg]
		kind := packageOfChecked(cp).Scope().Lookup(r.kind)
		if kind == nil {
			t.Fatalf("%s.%s is missing", r.pkg, r.kind)
		}
		ofKind := func(e ast.Expr) bool {
			typ := cp.Info.TypeOf(e)
			if p, ok := typ.(*types.Pointer); ok {
				typ = p.Elem()
			}
			named, ok := typ.(*types.Named)
			return ok && named.Obj() == kind
		}
		literals := 0
		for _, file := range cp.Files[:cp.NumProd] {
			ast.Inspect(file, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.CompositeLit:
					if !ofKind(v) {
						return true
					}
					literals++
					if !namesField(v, r.field) {
						t.Errorf("%s: this %s names no %s", module.Fset.Position(v.Pos()), r.kind, r.field)
					}
				case *ast.BinaryExpr:
					if v.Op != token.EQL && v.Op != token.NEQ {
						return true
					}
					for _, side := range []ast.Expr{v.X, v.Y} {
						if s, ok := ast.Unparen(side).(*ast.SelectorExpr); ok && s.Sel.Name == r.field && ofKind(s.X) {
							t.Errorf("%s: %s.%s is compared, not read", module.Fset.Position(v.Pos()), r.kind, r.field)
						}
					}
				}
				return true
			})
		}
		if literals < 2 {
			t.Errorf("%s has %d production literals, want one per instance and at least 2", r.kind, literals)
		}
	}
}

func namesField(lit *ast.CompositeLit, field string) bool {
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == field {
				return true
			}
		}
	}
	return false
}
