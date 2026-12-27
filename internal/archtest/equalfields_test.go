package archtest

import (
	"bytes"
	"go/ast"
	"go/printer"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// equalFieldRows are the two-game tables: each names its package, its row type
// and its two rows, by variable name. No variable names mean the two literals
// of the type that name a field, in source order.
var equalFieldRows = []struct{ dir, typ, first, second string }{
	{"pkg/sim", "gameProfile", "", ""},
	{"pkg/game", "gameFiles", "firstGameFiles", "secondGameFiles"},
	{"pkg/game", "campaignService", "", ""},
	{"pkg/game", "shopProfile", "chapterShopProfile", "bankShopProfile"},
	{"pkg/scriptprofile", "Profile", "First", "Second"},
	{"pkg/data", "SpellPresentation", "firstSpellPresentation", "secondSpellPresentation"},
}

const extendedMachineRow = "the extended machine's row, made from First, sets another value"

// equalFieldsKept are the fields that may hold one value in both rows, each
// with its reason: a value a mod may set, a number both games share by the
// owner's word, or a third row that differs.
var equalFieldsKept = map[string]string{
	"Profile.Pairs":             extendedMachineRow,
	"Profile.Actions":           extendedMachineRow,
	"Profile.Latches":           extendedMachineRow,
	"Profile.Triggers":          extendedMachineRow,
	"Profile.Variables":         extendedMachineRow,
	"Profile.Groups":            extendedMachineRow,
	"Profile.Extended":          extendedMachineRow,
	"Profile.Records":           extendedMachineRow,
	"SpellPresentation.brought": "a mod sets it: the spells it brings into the running table",
	// The viewer with no game's screen centres a notice on the map view.
	"gameFiles.missionScreen.NoticeOnScreen": "the viewer's own zero screen takes the other arm",
}

// A field that holds one value in both games' rows is no difference between
// them: the value belongs where it is used. Nested rows written as literals are
// compared field by field.
func TestNoProfileFieldHoldsOneValueInBothGames(t *testing.T) {
	root, kept := moduleRootForTest(t), map[string]bool{}
	for _, set := range equalFieldRows {
		p := parseRowPackage(t, filepath.Join(root, set.dir))
		a, b := p.rowPair(t, set.typ, set.first, set.second)
		names := p.fields[set.typ]
		if len(names) == 0 || len(a.fields) == 0 || len(b.fields) == 0 {
			t.Fatalf("%s: rows of %s not read", set.dir, set.typ)
		}
		var compare func(path string, x, y rowValue)
		compare = func(path string, x, y rowValue) {
			switch {
			case x.text == y.text:
				if equalFieldsKept[path] != "" {
					kept[path] = true
					return
				}
				t.Errorf("%s: %s holds %q in both games; state it where it is used", set.dir, path, x.text)
			case (x.fields != nil || x.text == "0") && (y.fields != nil || y.text == "0"):
				keys := map[string]bool{}
				for k := range x.fields {
					keys[k] = true
				}
				for k := range y.fields {
					keys[k] = true
				}
				for _, k := range slices.Sorted(maps.Keys(keys)) {
					compare(path+"."+k, p.field(x, k), p.field(y, k))
				}
			}
		}
		for _, name := range names {
			compare(set.typ+"."+name, p.field(a, name), p.field(b, name))
		}
	}
	for path := range equalFieldsKept {
		if !kept[path] {
			t.Errorf("exception %s no longer holds one value: remove it", path)
		}
	}
}

// rowValue is a row's expression in comparable form: text is "0" for every
// zero value, and fields holds the entries of a literal keyed by field name.
type rowValue struct {
	text   string
	fields map[string]ast.Expr
}

type rowPackage struct {
	fset   *token.FileSet
	files  []*ast.File
	values map[string]ast.Expr
	fields map[string][]string
}

func parseRowPackage(t *testing.T, dir string) *rowPackage {
	t.Helper()
	p := &rowPackage{fset: sourceFiles, values: map[string]ast.Expr{}, fields: map[string][]string{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parseDiskSource(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		p.files = append(p.files, f)
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok {
				p.declare(g)
			}
		}
	}
	return p
}

// declare records g's package values and struct field names. The first name of
// an iota block is the zero value.
func (p *rowPackage) declare(g *ast.GenDecl) {
	for i, spec := range g.Specs {
		switch s := spec.(type) {
		case *ast.ValueSpec:
			for n, name := range s.Names {
				if n < len(s.Values) {
					p.values[name.Name] = s.Values[n]
				}
				if id, ok := p.values[name.Name].(*ast.Ident); ok && i == 0 && n == 0 && id.Name == "iota" {
					p.values[name.Name] = &ast.BasicLit{Kind: token.INT, Value: "0"}
				} else if ok && id.Name == "iota" {
					delete(p.values, name.Name)
				}
			}
		case *ast.TypeSpec:
			if st, ok := s.Type.(*ast.StructType); ok {
				for _, f := range st.Fields.List {
					for _, name := range f.Names {
						p.fields[s.Name.Name] = append(p.fields[s.Name.Name], name.Name)
					}
				}
			}
		}
	}
}

func (p *rowPackage) rowPair(t *testing.T, typ, first, second string) (rowValue, rowValue) {
	t.Helper()
	if first != "" {
		return p.value(p.values[first]), p.value(p.values[second])
	}
	var rows []ast.Expr
	for _, f := range p.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok && len(lit.Elts) > 0 {
				if id, ok := lit.Type.(*ast.Ident); ok && id.Name == typ {
					rows = append(rows, lit)
				}
			}
			return true
		})
	}
	if len(rows) != 2 {
		t.Fatalf("%d literals of %s, want the two rows", len(rows), typ)
	}
	return p.value(rows[0]), p.value(rows[1])
}

func (p *rowPackage) field(v rowValue, name string) rowValue {
	return p.value(v.fields[name])
}

// value follows a package variable or constant to its literal; a nil
// expression is an omitted field.
func (p *rowPackage) value(e ast.Expr) rowValue {
	switch x := e.(type) {
	case nil:
		return rowValue{text: "0"}
	case *ast.Ident:
		if x.Name == "false" || x.Name == "nil" {
			return rowValue{text: "0"}
		}
		switch d := p.values[x.Name].(type) {
		case *ast.BasicLit, *ast.CompositeLit, *ast.Ident:
			return p.value(d)
		}
		return rowValue{text: x.Name}
	case *ast.SelectorExpr:
		// A field of a package row, as one row borrows the other's.
		if id, ok := x.X.(*ast.Ident); ok {
			if v := p.value(p.values[id.Name]); v.fields[x.Sel.Name] != nil {
				return p.field(v, x.Sel.Name)
			}
		}
	case *ast.BasicLit:
		if x.Value == "0" || x.Value == `""` {
			return rowValue{text: "0"}
		}
		if s, err := strconv.Unquote(x.Value); err == nil && x.Kind == token.STRING {
			return rowValue{text: strconv.Quote(s)}
		}
	case *ast.CompositeLit:
		if len(x.Elts) == 0 {
			return rowValue{text: "0"}
		}
		fields := map[string]ast.Expr{}
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if key, ok := kv.Key.(*ast.Ident); ok {
					fields[key.Name] = kv.Value
				}
			}
		}
		if len(fields) != len(x.Elts) {
			break
		}
		var parts []string
		for _, k := range slices.Sorted(maps.Keys(fields)) {
			if v := p.value(fields[k]).text; v != "0" {
				parts = append(parts, k+":"+v)
			}
		}
		if len(parts) == 0 {
			return rowValue{text: "0", fields: fields}
		}
		return rowValue{text: "{" + strings.Join(parts, ",") + "}", fields: fields}
	}
	var b bytes.Buffer
	if err := printer.Fprint(&b, p.fset, e); err != nil {
		return rowValue{text: err.Error()}
	}
	return rowValue{text: b.String()}
}
