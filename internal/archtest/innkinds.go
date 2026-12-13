package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// innKindTable is the one file that names a session Inn quest kind; every
// other place reads the table's row.
const innKindTable = "pkg/sim/innkinds.go"

// innKindNames are the quest kind constants.
var innKindNames = map[string]bool{
	"innKill": true, "innHunt": true, "innGroupKill": true, "innEscort": true, "innParcel": true, "innMessage": true,
	"innZombies": true, "innSkeletons": true, "innGhosts": true, "innIntercept": true, "innRaid": true, "innRival": true,
}

// LoadInnKindSources returns the non-test sources of pkg/sim by module-relative path.
func LoadInnKindSources(root string) (map[string]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, "pkg", "sim", "*.go"))
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		files[filepath.ToSlash(strings.TrimPrefix(p, root+string(filepath.Separator)))] = string(b)
	}
	return files, nil
}

// CheckInnKinds reports each read of a quest kind constant in a pkg/sim
// production source outside the kind table: a switch, a comparison or a
// literal on a kind's identity is a second builder of the kind.
func CheckInnKinds(files map[string]string) []Violation {
	var names []string
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var vs []Violation
	if _, ok := files[innKindTable]; !ok {
		return []Violation{{From: "pkg/sim", Reason: "no " + innKindTable + " - the quest kind table was not found"}}
	}
	for _, name := range names {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, files[name], parser.SkipObjectResolution)
		if err != nil {
			vs = append(vs, Violation{From: name, Reason: "source does not parse: " + err.Error()})
			continue
		}
		if name == innKindTable {
			continue
		}
		for _, decl := range f.Decls {
			if g, ok := decl.(*ast.GenDecl); ok && g.Tok == token.CONST {
				continue
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && innKindNames[id.Name] {
					vs = append(vs, Violation{From: name + ":" + strconv.Itoa(fset.Position(id.Pos()).Line), Import: id.Name,
						Reason: "quest kind named outside the kind table; read the row"})
				}
				return true
			})
		}
	}
	return vs
}
