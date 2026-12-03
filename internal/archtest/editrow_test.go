package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

const editRowBoolCeiling = 0
const editRowFuncCeiling = 0

type rowFieldCounts struct{ bools, funcs int }

func rowFieldCountsOf(root types.Type) map[string]rowFieldCounts {
	counts := map[string]rowFieldCounts{}
	seen := map[types.Type]bool{}
	var visit func(types.Type)
	visit = func(t types.Type) {
		if seen[t] {
			return
		}
		seen[t] = true
		switch v := t.Underlying().(type) {
		case *types.Pointer:
			visit(v.Elem())
		case *types.Map:
			visit(v.Key())
			visit(v.Elem())
		case *types.Array:
			visit(v.Elem())
		case *types.Slice:
			visit(v.Elem())
		case *types.Struct:
			var c rowFieldCounts
			for i := 0; i < v.NumFields(); i++ {
				field := v.Field(i).Type()
				switch f := field.Underlying().(type) {
				case *types.Basic:
					if f.Kind() == types.Bool {
						c.bools++
					}
				case *types.Signature:
					c.funcs++
				}
				visit(field)
			}
			if c != (rowFieldCounts{}) {
				counts[t.String()] = c
			}
		}
	}
	visit(root)
	return counts
}

// rowOneRowSelectors counts switches, comparisons and array tables in cp's
// production files that branch on a constant value set by only one row of
// tableVar (whose values are rowTypeName).
func rowOneRowSelectors(cp *CheckedPackage, tableVar, rowTypeName string) map[string]int {
	pkg := packageOfChecked(cp)
	rowObj := pkg.Scope().Lookup(rowTypeName)
	if rowObj == nil {
		return nil
	}
	rowStructs := map[*types.Struct]bool{}
	rowFields := map[*types.Var]bool{}
	seen := map[types.Type]bool{}
	var collectStructs func(types.Type)
	collectStructs = func(t types.Type) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		if named, ok := t.(*types.Named); ok && named.Obj().Pkg() != pkg {
			return
		}
		switch v := t.Underlying().(type) {
		case *types.Pointer:
			collectStructs(v.Elem())
		case *types.Map:
			collectStructs(v.Key())
			collectStructs(v.Elem())
		case *types.Array:
			collectStructs(v.Elem())
		case *types.Slice:
			collectStructs(v.Elem())
		case *types.Struct:
			rowStructs[v] = true
			for i := 0; i < v.NumFields(); i++ {
				f := v.Field(i)
				rowFields[f] = true
				collectStructs(f.Type())
			}
		}
	}
	collectStructs(rowObj.Type())

	info := cp.Info
	var tableLit *ast.CompositeLit
	for _, file := range cp.Files[:cp.NumProd] {
		for _, decl := range file.Decls {
			g, ok := decl.(*ast.GenDecl)
			if !ok || g.Tok != token.VAR {
				continue
			}
			for _, spec := range g.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if name.Name == tableVar && i < len(vs.Values) {
						if lit, ok := ast.Unparen(vs.Values[i]).(*ast.CompositeLit); ok {
							tableLit = lit
						}
					}
				}
			}
		}
	}
	if tableLit == nil || len(tableLit.Elts) < 2 {
		return nil
	}

	constRows := map[*types.Const]map[int]bool{}
	constFields := map[*types.Const]map[string]bool{}
	recordConst := func(rowIdx int, fieldName string, c *types.Const) {
		if b, ok := c.Type().Underlying().(*types.Basic); ok && b.Kind() == types.Bool {
			return
		}
		if constRows[c] == nil {
			constRows[c] = map[int]bool{}
		}
		constRows[c][rowIdx] = true
		if fieldName != "" {
			if constFields[c] == nil {
				constFields[c] = map[string]bool{}
			}
			constFields[c][fieldName] = true
		}
	}

	var walkValue func(rowIdx int, fieldName string, e ast.Expr)
	walkValue = func(rowIdx int, fieldName string, e ast.Expr) {
		e = ast.Unparen(e)
		switch x := e.(type) {
		case *ast.UnaryExpr:
			walkValue(rowIdx, fieldName, x.X)
		case *ast.Ident:
			if c, ok := info.Uses[x].(*types.Const); ok {
				recordConst(rowIdx, fieldName, c)
			}
		case *ast.SelectorExpr:
			if c, ok := info.Uses[x.Sel].(*types.Const); ok {
				recordConst(rowIdx, fieldName, c)
			}
		case *ast.CompositeLit:
			t := typeUnder(info.TypeOf(x))
			if ptr, ok := t.(*types.Pointer); ok {
				t = typeUnder(ptr.Elem())
			}
			st, isStruct := t.(*types.Struct)
			if isStruct && rowStructs[st] {
				for _, elt := range x.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					id, ok := kv.Key.(*ast.Ident)
					if !ok {
						continue
					}
					if f, ok := info.Uses[id].(*types.Var); ok && rowFields[f] {
						walkValue(rowIdx, f.Name(), kv.Value)
					}
				}
				return
			}
			for _, elt := range x.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					walkValue(rowIdx, fieldName, kv.Value)
				} else {
					walkValue(rowIdx, fieldName, elt)
				}
			}
		}
	}

	for rowIdx, elt := range tableLit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			walkValue(rowIdx, "", kv.Value)
		}
	}

	oneRowConst := map[*types.Const]bool{}
	for c, rows := range constRows {
		if len(rows) == 1 {
			oneRowConst[c] = true
		}
	}

	constOf := func(e ast.Expr) *types.Const {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			if c, ok := info.Uses[x].(*types.Const); ok {
				return c
			}
		case *ast.SelectorExpr:
			if c, ok := info.Uses[x.Sel].(*types.Const); ok {
				return c
			}
		}
		return nil
	}

	counts := map[string]int{}
	for _, file := range cp.Files[:cp.NumProd] {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			derived := map[types.Object]*types.Var{}
			var fieldOf func(ast.Expr) *types.Var
			fieldOf = func(e ast.Expr) *types.Var {
				switch x := ast.Unparen(e).(type) {
				case *ast.SelectorExpr:
					if f, ok := info.Uses[x.Sel].(*types.Var); ok && rowFields[f] {
						return f
					}
				case *ast.Ident:
					if obj := info.ObjectOf(x); obj != nil {
						return derived[obj]
					}
				case *ast.IndexExpr:
					return fieldOf(x.X)
				}
				return nil
			}
			markAssign := func(lhs, rhs []ast.Expr) {
				if len(lhs) != len(rhs) {
					return
				}
				for i, l := range lhs {
					id, ok := l.(*ast.Ident)
					if !ok {
						continue
					}
					if f := fieldOf(rhs[i]); f != nil {
						if obj := info.ObjectOf(id); obj != nil {
							derived[obj] = f
						}
					}
				}
			}
			for pass := 0; pass < 2; pass++ {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.AssignStmt:
						markAssign(n.Lhs, n.Rhs)
					case *ast.ValueSpec:
						lhs := make([]ast.Expr, len(n.Names))
						for i, name := range n.Names {
							lhs[i] = name
						}
						markAssign(lhs, n.Values)
					case *ast.RangeStmt:
						if f := fieldOf(n.X); f != nil {
							if id, ok := n.Value.(*ast.Ident); ok {
								if obj := info.ObjectOf(id); obj != nil {
									derived[obj] = f
								}
							}
						}
					}
					return true
				})
			}

			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SwitchStmt:
					if n.Tag == nil {
						return true
					}
					f := fieldOf(n.Tag)
					if f == nil {
						return true
					}
					for _, st := range n.Body.List {
						cc, ok := st.(*ast.CaseClause)
						if !ok {
							continue
						}
						for _, expr := range cc.List {
							if c := constOf(expr); c != nil && oneRowConst[c] && constFields[c][f.Name()] {
								counts[f.Name()]++
								return true
							}
						}
					}
				case *ast.BinaryExpr:
					if !profileComparison(n.Op) {
						return true
					}
					checkPair := func(a, b ast.Expr) bool {
						f := fieldOf(a)
						if f == nil {
							return false
						}
						if c := constOf(b); c != nil && oneRowConst[c] && constFields[c][f.Name()] {
							counts[f.Name()]++
							return true
						}
						return false
					}
					if !checkPair(n.X, n.Y) {
						checkPair(n.Y, n.X)
					}
				case *ast.CompositeLit:
					if _, isArr := typeUnder(info.TypeOf(n)).(*types.Array); !isArr {
						return true
					}
					for _, elt := range n.Elts {
						kv, ok := elt.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						if c := constOf(kv.Key); c != nil && oneRowConst[c] && c.Pkg() == pkg {
							for name := range constFields[c] {
								counts[name]++
							}
							break
						}
					}
				}
				return true
			})
		}
	}
	return counts
}

func TestEditRowHoldsDataAndOneKindsList(t *testing.T) {
	module, err := loadTypeCheckedModule(moduleRootForTest(t))
	if err != nil {
		t.Fatal(err)
	}
	cp := module.Packages["againrom/pkg/game"]
	pkg := packageOfChecked(cp)
	row := pkg.Scope().Lookup("editRow")
	if row == nil {
		t.Fatal("editRow is missing")
	}
	ceilings := map[string]rowFieldCounts{
		"againrom/pkg/game.editRow":       {editRowBoolCeiling, editRowFuncCeiling},
		"againrom/pkg/game.cellAdmission": {4, 0},
		"againrom/pkg/game.messageStore":  {1, 1},
		"againrom/pkg/game.ruleOutcome":   {2, 0},
		"againrom/pkg/game.textSource":    {3, 0},
		"againrom/pkg/mapload.MarkRow":    {1, 1},
		"againrom/pkg/mapload.MarkTable":  {1, 0},
	}
	actual := rowFieldCountsOf(row.Type())
	for name, got := range actual {
		if got != ceilings[name] {
			t.Errorf("%s holds %+v, ceiling %+v", name, got, ceilings[name])
		}
	}
	for name, want := range ceilings {
		if _, ok := actual[name]; !ok && want != (rowFieldCounts{}) {
			t.Errorf("drop the unused ceiling for %s", name)
		}
	}
	selectorCeilings := map[string]int{
		"descriptionField": 1,
		"groups":           1,
		"heightZero":       1,
		"placementSources": 1,
		"unitNoRowKeys":    1,
		"unitParts":        1,
	}
	selectors := rowOneRowSelectors(cp, "editRows", "editRow")
	for name, got := range selectors {
		if got != selectorCeilings[name] {
			t.Errorf("editRow.%s has %d one-row selector(s), ceiling %d", name, got, selectorCeilings[name])
		}
	}
	for name, want := range selectorCeilings {
		if _, ok := selectors[name]; !ok && want != 0 {
			t.Errorf("drop the unused one-row selector ceiling for editRow.%s", name)
		}
	}
	files := gameSources(t)
	for name, text := range files {
		if strings.Contains(text, "addKinds") {
			t.Errorf("%s names addKinds: the Add palette's kinds are the row's adds", name)
		}
		if name != "mapeditrow.go" && strings.Contains(text, "[]ui.RecordKind{ui.KindEnchantment, ui.KindUnit") {
			t.Errorf("%s lists the Add palette's kinds again", name)
		}
	}
}

func TestEditRowCountsNestedFields(t *testing.T) {
	module := checkedFixture(t, fixturePackage{path: "fixture", files: map[string]string{
		"row.go": `package fixture
type flag bool
type lookup func(int) string
type child struct { a, b flag; f lookup }
type row struct { nodes map[string][]*child; flags map[string]bool; child *child }`,
	}})
	pkg := packageOfChecked(module.Packages["fixture"])
	got := rowFieldCountsOf(pkg.Scope().Lookup("row").Type())
	if len(got) != 1 || got["fixture.child"] != (rowFieldCounts{2, 1}) {
		t.Fatalf("nested field counts %v", got)
	}
}

func TestEditRowCountsOneRowSelectors(t *testing.T) {
	module := checkedFixture(t, fixturePackage{path: "fixture", files: map[string]string{
		"row.go": `package fixture
type mode int
const (
	modeFirst mode = iota
	modeSecond
)
type step int
const (
	stepShared step = iota
	stepOnlyFirst
)
const (
	kindFirst  = "guest"
	kindSecond = "replace"
)
type row struct {
	m     mode
	steps []step
	kind  string
}
var rows = map[int]*row{
	1: {m: modeFirst, steps: []step{stepShared, stepOnlyFirst}, kind: kindFirst},
	2: {m: modeSecond, steps: []step{stepShared}, kind: kindSecond},
}
func use(r *row, runtimeKind string) int {
	n := 0
	if r.m == modeSecond {
		n++
	}
	for _, s := range r.steps {
		switch s {
		case stepOnlyFirst:
			n++
		}
	}
	t := [...]int{modeFirst: 1, modeSecond: 2}
	n += t[r.m]
	if r.kind == runtimeKind {
		n++
	}
	return n
}`,
	}})
	got := rowOneRowSelectors(module.Packages["fixture"], "rows", "row")
	want := map[string]int{"m": 2, "steps": 1}
	if len(got) != len(want) {
		t.Fatalf("one-row selectors = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %d, want %d (all: %v)", k, got[k], v, got)
		}
	}
}
