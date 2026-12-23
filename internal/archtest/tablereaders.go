package archtest

import (
	"go/ast"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// TableReadersAllowed are the production files that may name the terrain cost
// table's file or parse a definition table directly, each with its reason.
var TableReadersAllowed = map[string]string{
	"pkg/game/table.go":             "the one terrain cost reader and the one definition table parse",
	"pkg/game/gamefiles.go":         "the game rows that hold the terrain cost table's address",
	"cmd/classdump/campaign.go":     "a dump tool that parses a bare archive's definition table",
	"internal/toolwalk/toolwalk.go": "the tools' one opener of a bare archive's definition table",

	"internal/archtest/tablereaders.go": "this scan names what it looks for",
}

// TableReaderSites lists the production files not allowed that hold a string
// literal naming the terrain cost table's file or call databin.Parse. Tests
// name both as fixture data.
func TableReaderSites(root string) ([]string, error) {
	var sites []string
	for _, top := range []string{"pkg", "cmd", "internal"} {
		list, err := sourceList(root, productionGo, top)
		for _, f := range list {
			if _, ok := TableReadersAllowed[f.Rel]; ok {
				continue
			}
			sites = append(sites, tableReadersInSource(f.Rel, f.Src)...)
		}
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(sites)
	return sites, nil
}

func tableReadersInSource(name string, src []byte) []string {
	fset := sourceFiles
	file, err := parseSource(name, src)
	if err != nil {
		return nil
	}
	var hits []string
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			if s, err := strconv.Unquote(n.Value); n.Kind == token.STRING && err == nil && strings.Contains(strings.ToLower(s), "data/map.reg") {
				hits = append(hits, name+":"+strconv.Itoa(fset.Position(n.Pos()).Line))
			}
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Parse" {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "databin" {
					hits = append(hits, name+":"+strconv.Itoa(fset.Position(n.Pos()).Line))
				}
			}
		}
		return true
	})
	return hits
}
