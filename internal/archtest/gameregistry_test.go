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

// gameRegistryNames are the names of a game and of a game's unrecognised
// build. pkg/base answers every question about a game from its game table,
// so production code compares none of them.
var gameRegistryNames = map[string]bool{"GameROM1": true, "GameROM2": true, "ROM1": true, "ROM2": true}

// gameRegistryAllowed are the sites, file#function, that still compare a game
// constant, each with its reason.
var gameRegistryAllowed = map[string]string{
	"pkg/game/campaignfirst.go#ownsGame":  "the first campaign service refuses another game's save",
	"pkg/game/campaignsecond.go#ownsGame": "the second campaign service refuses another game's save",
}

// gameRegistryComparisons reports, file#function, each ==, != or case naming
// a game constant or an unrecognised build's id, and each SameGame call
// taking one, in the given production sources.
func gameRegistryComparisons(t *testing.T, files map[string]string) []string {
	t.Helper()
	named := func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.Ident:
			return gameRegistryNames[x.Name]
		case *ast.SelectorExpr:
			id, ok := x.X.(*ast.Ident)
			return ok && id.Name == "base" && gameRegistryNames[x.Sel.Name]
		}
		return false
	}
	var out []string
	for name, src := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			site := name + "#"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				site += fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.BinaryExpr:
					if (x.Op == token.EQL || x.Op == token.NEQ) && (named(x.X) || named(x.Y)) {
						out = append(out, site)
					}
				case *ast.CaseClause:
					for _, e := range x.List {
						if named(e) {
							out = append(out, site)
						}
					}
				case *ast.CallExpr:
					if worldGameName(x.Fun) == "SameGame" {
						for _, a := range x.Args {
							if named(a) {
								out = append(out, site)
							}
						}
					}
				}
				return true
			})
		}
	}
	sort.Strings(out)
	return out
}

// No production code compares a game: detection, the edition, Known and the
// generic ids read the game table, and only the named campaign service sites
// remain. Planted comparisons in each form are found.
func TestNoGameIsComparedOutsideTheGameTable(t *testing.T) {
	planted := gameRegistryComparisons(t, map[string]string{
		"pkg/base/x.go": "package base\nfunc a(g Game) bool { return g == GameROM2 }\nfunc b(id string) bool { return ROM1 != id }\n" +
			"func c(g Game) { switch g { case GameROM1: } }\nfunc d(g Game) bool { return SameGame(g, GameROM2) }\n",
		"pkg/game/y.go": "package game\nfunc e(g base.Game) bool { return g == base.GameROM1 }\nfunc f(g base.Game) bool { return g == other.GameROM1 }\n",
	})
	if want := "pkg/base/x.go#a pkg/base/x.go#b pkg/base/x.go#c pkg/base/x.go#d pkg/game/y.go#e"; strings.Join(planted, " ") != want {
		t.Fatalf("planted comparisons found as %v, want %s", planted, want)
	}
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
	if _, ok := files["pkg/base/games.go"]; !ok {
		t.Fatal("pkg/base/games.go is missing; the scan guards nothing")
	}
	seen := map[string]bool{}
	for _, site := range gameRegistryComparisons(t, files) {
		seen[site] = true
		if gameRegistryAllowed[site] == "" {
			t.Errorf("%s compares a game; read the game table or the edition", site)
		}
	}
	for site := range gameRegistryAllowed {
		if !seen[site] {
			t.Errorf("%s no longer compares a game; drop it from gameRegistryAllowed", site)
		}
	}
}
