package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
)

// recordSetRoute names, per call, the pkg/game functions that may make it:
// a set of map records is written on one copy of the map by setEdit and
// walked step by step by applySteps (a dry group runs the same grouping on a
// copy it drops), and deleteRecord is the delete rule the
// single and the set delete and a resize's crop share.
var recordSetRoute = map[string][]string{
	"batchOn":      {"setEdit", "GroupEdits", "addOn"},
	"applySteps":   {"GroupEdits", "DeleteRecords", "placeGroup"},
	"deleteRecord": {"Delete", "DeleteRecords", "resizeRemove"},
}

// recordSetCallers lists, as "call in function", each call of recordSetRoute
// that a function outside its allowed list makes in pkg/game's own sources.
func recordSetCallers(t *testing.T, files map[string]string) []string {
	t.Helper()
	var out []string
	for name, source := range files {
		if !strings.HasPrefix(name, "pkg/game/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, source, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				var callee string
				switch c := call.Fun.(type) {
				case *ast.Ident:
					callee = c.Name
				case *ast.SelectorExpr:
					callee = c.Sel.Name
				}
				if allowed, ok := recordSetRoute[callee]; ok {
					found := false
					for _, a := range allowed {
						found = found || a == fn.Name.Name
					}
					if !found {
						out = append(out, callee+" in "+fn.Name.Name+" ("+name+")")
					}
				}
				return true
			})
		}
	}
	sort.Strings(out)
	return out
}

func TestRecordSetScanNamesAStrayCaller(t *testing.T) {
	got := recordSetCallers(t, map[string]string{
		"pkg/game/a.go":      "package game\nfunc (s *S) setEdit() { s.batchOn(m, nil) }\nfunc (s *S) other() { s.batchOn(m, nil); deleteRecord(m, k, 1) }\n",
		"pkg/game/a_test.go": "package game\nfunc other() { deleteRecord(m, k, 1) }\n",
		"pkg/ui/b.go":        "package ui\nfunc other() { deleteRecord(m, k, 1) }\n",
	})
	if len(got) != 2 || got[0] != "batchOn in other (pkg/game/a.go)" || got[1] != "deleteRecord in other (pkg/game/a.go)" {
		t.Fatalf("recordSetCallers = %v", got)
	}
}

// TestRecordSetsShareOneRoute holds the window's selection and the MCP rule
// call to one route for moving, cloning and deleting a set of records.
func TestRecordSetsShareOneRoute(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := FindModuleRoot(wd)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LoadRandomnessSources(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := recordSetCallers(t, files); len(got) != 0 {
		t.Fatalf("a function outside the one set route edits a record set: %v", got)
	}
}
