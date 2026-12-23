package archtest

import (
	"go/ast"
	"go/token"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// scrollListHome holds the rows of the interface's lists and the bar and key
// steps of a picker; scrollSpecHome holds the row's type, its steps and the
// launcher's row.
const (
	scrollListHome = "pkg/ui/scrolllist.go"
	scrollSpecHome = "pkg/ui/widgetkit/scrollspec.go"
)

// scrollListFuncs are the functions and methods of the model by their file.
var scrollListFuncs = map[string][]string{
	scrollListHome: {"listKey", "listBarRequest", "editorWheelRows", "barStep", "scrollSpec"},
	scrollSpecHome: {"WheelStep", "KeyStep", "WheelAccumulated", "ListTop", "ScrollSpec", "LauncherList"},
}

// scrollListRoots are the directories whose production code is scanned.
var scrollListRoots = []string{"pkg/ui", "cmd/starter"}

// scrollWheelReaders are the functions allowed to read a wheel reading outside
// the model, with what they use it for: the two input samplers, the brush
// radius and the viewer's zoom, none of which moves a list.
var scrollWheelReaders = map[string]map[string]bool{
	"Wheel":        {"pkg/ui/app.go:readAppInput": true, "pkg/ui/viewer.go:readInput": true},
	"WheelNotches": {"pkg/ui/mapeditorbrush.go:brushWheel": true},
	"wheelSign":    {"pkg/ui/viewer.go:step": true},
	// The editor's wheel has one route, scrollAreas through scrollWheel; the
	// tooltip page is the one other reader.
	"editorWheelRows": {"pkg/ui/mapeditorscroll.go:scrollWheel": true, "pkg/ui/mapeditorhover.go:scrollTip": true},
}

// scrollFocusMovers are the functions whose Move with a literal moves a
// character-creation control focus, not a list.
var scrollFocusMovers = map[string]bool{
	"pkg/ui/app.go:stepChargen": true, "pkg/ui/app.go:stepChargenDetailed": true, "pkg/ui/app.go:stepPreCreate": true,
}

// scrollBarDispatchers are the functions allowed to dispatch a bar request
// outside the model: none, every owner is applied by scrollOwner.apply.
var scrollBarDispatchers = map[string]bool{}

// scrollStepCalls are the calls that move a list by a count.
var scrollStepCalls = map[string]bool{
	"Move": true, "MoveChoice": true, "Scroll": true, "scroll": true, "ScrollPack": true,
	"WorldMapMove": true, "scrollShop": true, "helpScrollBy": true,
}

var scrollStepConst = regexp.MustCompile(`(?i)wheel(rows|lines|step)`)

var scrollBarRequests = map[string]bool{"barLineUp": true, "barLineDown": true, "barPageUp": true, "barPageDown": true}

// ScrollListSites lists the places in production code of pkg/ui and
// cmd/starter that step a list beside the one list model: a read of a wheel
// field, a call of the sampler or of a wheel accessor outside its use, a
// function of the model declared elsewhere, a scrollSpec literal outside the
// model, a step count written as a number, a named wheel step declared
// elsewhere, and a bar request dispatched by a switch. Tests are not scanned.
func ScrollListSites(root string) ([]string, error) {
	var sites []string
	for _, top := range scrollListRoots {
		list, err := sourceList(root, func(rel string) bool { return productionGo(rel) && scrollListFuncs[rel] == nil }, top)
		for _, f := range list {
			sites = append(sites, scrollListInSource(f.Rel, f.Src)...)
		}
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(sites)
	return sites, nil
}

// ScrollListHomeHolds reports whether the model's files declare its functions
// and types, so that a rename cannot leave the scan with nothing to exempt.
func ScrollListHomeHolds(root string) (bool, error) {
	for home, names := range scrollListFuncs {
		src, err := readSource(filepath.Join(root, filepath.FromSlash(home)))
		if err != nil {
			return false, err
		}
		file, err := parseSource(home, src)
		if err != nil {
			return false, err
		}
		found := map[string]bool{}
		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				found[d.Name.Name] = true
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						found[s.Name.Name] = true
					case *ast.ValueSpec:
						found[s.Names[0].Name] = true
					}
				}
			}
		}
		for _, name := range names {
			if !found[name] {
				return false, nil
			}
		}
	}
	return true, nil
}

func scrollListInSource(name string, src []byte) []string {
	fset := sourceFiles
	file, err := parseSource(name, src)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var hits []string
	add := func(pos token.Pos, what string) {
		site := name + ":" + strconv.Itoa(fset.Position(pos).Line) + " " + what
		if !seen[site] {
			seen[site] = true
			hits = append(hits, site)
		}
	}
	inModel := map[string]bool{}
	for _, names := range scrollListFuncs {
		for _, f := range names {
			inModel[f] = true
		}
	}
	for _, decl := range file.Decls {
		if gd, ok := decl.(*ast.GenDecl); ok && (gd.Tok == token.CONST || gd.Tok == token.VAR) {
			for _, s := range gd.Specs {
				if vs, ok := s.(*ast.ValueSpec); ok {
					for _, v := range vs.Values {
						ast.Inspect(v, func(n ast.Node) bool {
							if lit, ok := n.(*ast.CompositeLit); ok {
								if scrollSpecType(lit.Type) {
									add(lit.Pos(), "a scrollSpec row is written beside the list model")
								}
							}
							return true
						})
					}
					for _, id := range vs.Names {
						if scrollStepConst.MatchString(id.Name) {
							add(id.Pos(), id.Name+" is a wheel step declared beside the list model")
						}
					}
				}
			}
		}
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		home := name + ":" + fn.Name.Name
		if inModel[fn.Name.Name] && (fn.Recv == nil || scrollSpecReceiver(fn.Recv)) {
			add(fn.Pos(), fn.Name.Name+" is declared beside the list model")
		}
		if fn.Body == nil {
			continue
		}
		hasListWheel := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "LauncherList" {
				hasListWheel = true
			}
			return true
		})
		writes := map[ast.Node]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, l := range n.Lhs {
					writes[l] = true
				}
			case *ast.SelectorExpr:
				if n.Sel.Name == "WheelY" && !writes[n] {
					add(n.Pos(), "a wheel field is read beside the list model")
				}
			case *ast.CompositeLit:
				if scrollSpecType(n.Type) {
					add(n.Pos(), "a scrollSpec row is written beside the list model")
				}
			case *ast.CaseClause:
				if !scrollBarDispatchers[home] {
					for _, e := range n.List {
						if id, ok := e.(*ast.Ident); ok && scrollBarRequests[id.Name] {
							add(e.Pos(), "a bar request "+id.Name+" is dispatched beside the list model")
						}
					}
				}
			case *ast.CallExpr:
				callee := calleeName(n)
				if homes, ok := scrollWheelReaders[callee]; ok && !homes[home] && !(callee == "Wheel" && hasListWheel) {
					add(n.Pos(), callee+" is called outside the list model")
				}
				if scrollStepCalls[callee] && !scrollFocusMovers[home] {
					for _, a := range n.Args {
						if scrollLiteralStep(a) {
							add(a.Pos(), callee+" is given a step written as a number")
						}
					}
				}
			}
			return true
		})
	}
	return hits
}

// scrollSpecReceiver reports a method of the model's spec type.
func scrollSpecReceiver(r *ast.FieldList) bool {
	if len(r.List) != 1 {
		return false
	}
	t := r.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	return scrollSpecType(t)
}

// scrollSpecType reports the spec type under either of its names.
func scrollSpecType(t ast.Expr) bool {
	if sel, ok := t.(*ast.SelectorExpr); ok {
		t = sel.Sel
	}
	id, ok := t.(*ast.Ident)
	return ok && strings.EqualFold(id.Name, "scrollSpec")
}

// scrollLiteralStep reports a non-zero integer literal, signed or not.
func scrollLiteralStep(e ast.Expr) bool {
	if u, ok := e.(*ast.UnaryExpr); ok && (u.Op == token.SUB || u.Op == token.ADD) {
		e = u.X
	}
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.INT && lit.Value != "0"
}
