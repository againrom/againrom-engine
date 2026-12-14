package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// The frame layer scan: each frame is one layer set walked by the window and
// CPU executors (drawLayerSet and composeLayerSet) — missionLayers from
// Viewer.drawLayers and Viewer.headlessMissionFrame, townLayers from App.Draw
// and App.headlessFrame — and the final-frame filter rule is one table,
// stageOf in pkg/ui/framestage.go. In pkg/ui production code it refuses a
// filter name compared (==, != or a switch case) outside framestage.go, and
// any use of either layer set outside its declaration and its two callers.

var missionFilterNames = map[string]bool{"filterSmooth": true, "filterSharp": true, "filterPixel": true}

type frameLayerSet struct {
	name    string
	walkers map[string]bool
	allowed string
}

var frameLayerSets = []frameLayerSet{
	{
		name:    "missionLayers",
		walkers: map[string]bool{"Viewer.drawLayers": true, "Viewer.headlessMissionFrame": true},
		allowed: "Viewer.drawLayers and Viewer.headlessMissionFrame",
	},
	{
		name:    "townLayers",
		walkers: map[string]bool{"App.Draw": true, "App.headlessFrame": true},
		allowed: "App.Draw and App.headlessFrame",
	},
}

// CheckMissionFrame reports every second filter rule and every unauthorized
// use of missionLayers or townLayers. files is keyed by module-relative slash
// path.
func CheckMissionFrame(files map[string]string) []Violation {
	var names []string
	for name := range files {
		if strings.HasPrefix(name, "pkg/ui/") && !strings.Contains(strings.TrimPrefix(name, "pkg/ui/"), "/") &&
			!strings.HasSuffix(name, "_test.go") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	rules := make(map[string]frameLayerSet, len(frameLayerSets))
	for _, s := range frameLayerSets {
		rules[s.name] = s
	}
	var vs []Violation
	declared := make(map[string]bool, len(frameLayerSets))
	for _, name := range names {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, files[name], parser.SkipObjectResolution)
		if err != nil {
			vs = append(vs, Violation{From: name, Reason: "source does not parse: " + err.Error()})
			continue
		}
		at := func(n ast.Node) string { return name + ":" + strconv.Itoa(fset.Position(n.Pos()).Line) }
		filterName := func(e ast.Expr) bool {
			id, ok := e.(*ast.Ident)
			return ok && missionFilterNames[id.Name]
		}
		for _, d := range f.Decls {
			caller := ""
			var own map[*ast.Ident]bool
			switch d := d.(type) {
			case *ast.FuncDecl:
				caller = d.Name.Name
				if recv := receiverName(d.Recv); recv != "" {
					caller = recv + "." + caller
				}
			case *ast.GenDecl:
				own = map[*ast.Ident]bool{}
				for _, sp := range d.Specs {
					if vsp, ok := sp.(*ast.ValueSpec); ok {
						for _, id := range vsp.Names {
							if _, ok := rules[id.Name]; ok {
								own[id], declared[id.Name] = true, true
							}
						}
					}
				}
			}
			ast.Inspect(d, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.BinaryExpr:
					if (n.Op == token.EQL || n.Op == token.NEQ) && (filterName(n.X) || filterName(n.Y)) && name != "pkg/ui/framestage.go" {
						vs = append(vs, Violation{From: at(n), Reason: "a frame filter compared outside framestage.go; ask stageOf"})
					}
				case *ast.CaseClause:
					for _, e := range n.List {
						if filterName(e) && name != "pkg/ui/framestage.go" {
							vs = append(vs, Violation{From: at(e), Reason: "a frame filter switched on outside framestage.go; ask stageOf"})
						}
					}
				case *ast.Ident:
					if rule, ok := rules[n.Name]; ok && !rule.walkers[caller] && !own[n] {
						vs = append(vs, Violation{From: at(n), Reason: rule.name + " used outside " + rule.allowed})
					}
				}
				return true
			})
		}
	}
	for _, s := range frameLayerSets {
		if !declared[s.name] {
			vs = append(vs, Violation{From: "pkg/ui", Reason: "no " + s.name + " declaration scanned - the mission frame scan found nothing to read"})
		}
	}
	return vs
}
