package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// The inn page's one builder of each part: the profile table, the function
// that picks a profile from it, the row producer and the function that
// calls it, and the table of named words a caption slot reads.
const (
	innProfileTable  = "hostInnProfiles"
	innProfilePicker = "hostInnProfile"
	// innProfileInit sets the table: its rows hold seat functions that reach
	// the picker, which a package-level initializer may not.
	innProfileInit  = "init"
	innRowProducer  = "innPageRows"
	innRowCaller    = "innRows"
	innCaptionWords = "namedMainWords"
)

// innProfileTypes are the profile types only the profile table builds.
var innProfileTypes = map[string]bool{"innProfile": true, "innRowProfile": true}

// innCaptionFields are the named words a tavern button caption reads; only
// the caption word table names them.
var innCaptionFields = map[string]bool{"TavernHire": true, "TavernFire": true, "TavernTalk": true, "TavernExit": true}

// innBoardReaders are the functions that read an Inn row's quest board.
var innBoardReaders = map[string]bool{"questPage": true, "pageRoom": true, "questListButton": true}

// innPageViewBuilders are the room page view's methods that build a page:
// page lays out the inn page an inn profile row describes, and ControlAt
// hit-tests it. Another view method building a page is a second content
// method of one Inn kind; that kind is a row of the profile table.
var innPageViewBuilders = map[string]bool{"page": true, "ControlAt": true}

// innPageNameEntries are the functions that may still compare a room's page
// with the inn page names, each with the reason it is not an inn page fork.
var innPageNameEntries = map[string]string{
	"innPage":               "the one statement of the inn page key; a description may hold an inn page with no seats",
	"checkTownStateBinding": "the catalog check binding a page to its offer source, not a row, caption or profile",
}

// CheckInnPage reports, over pkg/game production sources as
// LoadDrawnTextSources returns them, each second builder of the inn page:
// a read of the profile table outside its picker, a profile literal, a call
// of the row producer outside its caller, a read of a named caption word
// outside the caption word table, a comparison or case of a .Page selector
// with "tavern" or "inn" outside innPageNameEntries, and a room page built
// by a roomPageView method outside innPageViewBuilders.
func CheckInnPage(files map[string]string) []Violation {
	names := make([]string, 0, len(files))
	for name := range files {
		if strings.HasPrefix(name, "pkg/game/") {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return []Violation{{From: "pkg/game", Reason: "no sources scanned - the inn page scan found nothing to read"}}
	}
	sort.Strings(names)
	var vs []Violation
	for _, name := range names {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, files[name], parser.SkipObjectResolution)
		if err != nil {
			vs = append(vs, Violation{From: name, Reason: "source does not parse: " + err.Error()})
			continue
		}
		at := func(n ast.Node) string { return name + ":" + strconv.Itoa(fset.Position(n.Pos()).Line) }
		for _, decl := range f.Decls {
			owner, body := "", ast.Node(decl)
			switch d := decl.(type) {
			case *ast.FuncDecl:
				owner = d.Name.Name
				vs = append(vs, innPageContentFork(d, at)...)
			case *ast.GenDecl:
				owner = genDeclName(d)
			}
			vs = append(vs, innPageForks(body, owner, at)...)
		}
	}
	return vs
}

// genDeclName is the name a one-spec var declaration declares, else "".
func genDeclName(d *ast.GenDecl) string {
	if len(d.Specs) != 1 {
		return ""
	}
	if v, ok := d.Specs[0].(*ast.ValueSpec); ok && len(v.Names) == 1 {
		return v.Names[0].Name
	}
	return ""
}

var innOfferSourceMarkers = map[string]bool{
	"choice": true, "InnOption": true, "InnOptions": true, "ChooseInn": true, "innMapChoice": true,
}

// innPageContentFork reports a roomPageView method outside
// innPageViewBuilders that calls buildRoomPage.
func innPageContentFork(d *ast.FuncDecl, at func(ast.Node) string) []Violation {
	if d.Recv == nil || len(d.Recv.List) != 1 || d.Body == nil || innPageViewBuilders[d.Name.Name] {
		return nil
	}
	typ := d.Recv.List[0].Type
	if p, ok := typ.(*ast.StarExpr); ok {
		typ = p.X
	}
	if id, ok := typ.(*ast.Ident); !ok || id.Name != "roomPageView" {
		return nil
	}
	var vs []Violation
	ast.Inspect(d.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "buildRoomPage" {
				vs = append(vs, Violation{From: at(c), Reason: d.Name.Name + " builds a room page beside page; an Inn kind's page is a row of " + innProfileTable})
			}
		}
		return true
	})
	return vs
}

func innPageForks(body ast.Node, owner string, at func(ast.Node) string) []Violation {
	var vs []Violation
	report := func(n ast.Node, reason string) { vs = append(vs, Violation{From: at(n), Reason: reason}) }
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.TypeSpec:
			if x.Name.Name == "innOffer" {
				ast.Inspect(x.Type, func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok && (id.Name == "choice" || id.Name == "InnOption") {
						report(id, "innOffer declares source-only "+id.Name+"; map choices fill innOfferRow")
					}
					return true
				})
			}
		case *ast.Ident:
			if x.Name == innProfileTable && owner != innProfileTable && owner != innProfileInit && owner != innProfilePicker {
				report(x, owner+" reads "+innProfileTable+"; an inn profile is picked by "+innProfilePicker+" only")
			}
			if (owner == innRowProducer || owner == "innAct") && innOfferSourceMarkers[x.Name] {
				report(x, owner+" branches on offer source "+x.Name+"; read the one innOfferRow")
			}
		case *ast.CompositeLit:
			if id, ok := x.Type.(*ast.Ident); ok && innProfileTypes[id.Name] && owner != innProfileTable && owner != innProfileInit {
				report(x, owner+" builds an "+id.Name+" literal; inn profiles are rows of "+innProfileTable)
			}
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && id.Name == innRowProducer && owner != innRowCaller {
				report(x, owner+" calls "+innRowProducer+"; the inn page rows are produced by "+innRowCaller+" only")
			}
		case *ast.SelectorExpr:
			if x.Sel.Name == "board" && !innBoardReaders[owner] {
				report(x, owner+" reads an Inn row's board; only "+"questPage, pageRoom and questListButton read it")
			}
			if innCaptionFields[x.Sel.Name] && owner != innCaptionWords {
				report(x, owner+" reads the named word "+x.Sel.Name+"; a button caption comes from its button row through "+innCaptionWords)
			}
		case *ast.BinaryExpr:
			if (x.Op == token.EQL || x.Op == token.NEQ) && (innPageName(x.X, x.Y) || innPageName(x.Y, x.X)) {
				if _, ok := innPageNameEntries[owner]; !ok {
					report(x, owner+" compares a page with an inn page name; an inn page is a room with seats")
				}
			}
		case *ast.SwitchStmt:
			if sel, ok := x.Tag.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Page" {
				return true
			}
			if _, ok := innPageNameEntries[owner]; ok {
				return true
			}
			for _, c := range x.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					if innPageLiteral(e) {
						report(e, owner+" switches a page on an inn page name; an inn page is a room with seats")
					}
				}
			}
		}
		return true
	})
	return vs
}

// innPageName reports whether page is a .Page selector and name an inn page
// name literal.
func innPageName(page, name ast.Expr) bool {
	sel, ok := page.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Page" && innPageLiteral(name)
}

func innPageLiteral(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.STRING && (lit.Value == `"tavern"` || lit.Value == `"inn"`)
}
