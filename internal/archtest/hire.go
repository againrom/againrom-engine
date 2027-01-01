package archtest

import (
	"go/ast"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// The hire scan: pkg/game/hire.go holds the hire rows of both games, the one
// producer hireMembers, the one transaction hireDeal.run and the one walk at
// a mission's end, hireProfile.endMission. Outside that file no production
// source names a second-game hire slot (bank 511..571 or the slot constants),
// sets a hire field of a campaign actor spec, writes a first-game hire flag
// or pool except where hireWriters names it, names a game's hire profile
// except where hireProfileFiles does, adds a method to hireDeal, makes a hire
// row outside hireRowFiles, or finds a character's row outside characterRows;
// no source but hireNumberFile holds a hire number against the last of a
// game; and no source anywhere declares a retired second producer or walk.
const hireFile = "pkg/game/hire.go"

var hireSlotNames = map[string]bool{"secondHireSlots": true, "secondHireSelection": true, "secondHireAvailability": true, "secondHireTown": true}

var retiredHireBuilders = map[string]bool{"mercenaryHire": true, "mercenaryReturn": true, "hireOrFire": true, "buildMercenarySquad": true,
	"buildSiegeSquad": true, "missionParty": true, "innHires": true, "keyedCampaignActor": true}

// retiredHireEnds are the walks at a mission's end that
// hireProfile.endMission and hireProfile.count replaced.
var retiredHireEnds = map[string]bool{"mercenaryBoundary": true, "liveMercenaries": true, "departHires": true, "loseHires": true, "fallenHires": true}

// hireProfileFiles are the files that pick a game's hire profile: the rows of
// its files and of its record reader. Any other source asks hireProfile.
var hireProfileFiles = map[string]bool{hireFile: true, "pkg/game/gamefiles.go": true, "pkg/game/savread.go": true}

// hireWriters names the functions that may write or hand out a first-game
// hire flag or pool outside hire.go: a new town's stock, the restores of a
// save, and squadDeal, which hands the flag to the transaction. None runs at
// a mission's end.
var hireWriters = map[string]bool{"pkg/game/town.go:newTownState": true, "pkg/game/town.go:newTownFromCampaignProgress": true,
	"pkg/game/save.go:restoreTown": true, "pkg/game/towntravel.go:restoreTowns": true}

// hireRowFiles make hire rows: the games' own and the step of the mods' layer.
var hireRowFiles = map[string]bool{hireFile: true, "pkg/game/modhires.go": true}

// characterRows are the files that ask for a character's definition row: the
// figure of a guest, and the body of a mod's own hire.
var characterRows = map[string]bool{"pkg/game/guestgear.go": true, "pkg/game/hirebody.go": true}

// hireNumberFile says which numbers are a game's hires and which a mod's own.
const hireNumberFile = "pkg/mapload/membership.go"

// hireNumberNames are the names a hire's number goes by.
var hireNumberNames = map[string]bool{"CampaignHire": true, "CampaignHireID": true, "MercenaryType": true, "TavernType": true, "Hire": true, "Identity": true, "identity": true}

// CheckHire reports every hire shape outside the hire rows. files is keyed
// by module-relative slash path, as LoadDrawnTextSources returns it.
func CheckHire(files map[string]string) []Violation {
	if len(files) == 0 {
		return []Violation{{From: "pkg", Reason: "no sources scanned - the hire scan found nothing to read"}}
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var vs []Violation
	for _, name := range names {
		if !strings.HasPrefix(name, "pkg/") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := sourceFiles
		f, err := parseSource(name, files[name])
		if err != nil {
			vs = append(vs, Violation{From: name, Reason: "source does not parse: " + err.Error()})
			continue
		}
		at := func(n ast.Node) string { return name + ":" + strconv.Itoa(fset.Position(n.Pos()).Line) }
		for _, decl := range f.Decls {
			owner := "package scope"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				owner = fn.Name.Name
				if retiredHireBuilders[owner] {
					vs = append(vs, Violation{From: at(fn), Reason: owner + " is a retired second hire producer; hires are built by hireMembers from the hire rows"})
				}
				if retiredHireEnds[owner] {
					vs = append(vs, Violation{From: at(fn), Reason: owner + " is a retired second walk at a mission's end; hireProfile.endMission settles the hires"})
				}
				if recv := receiverName(fn.Recv); recv == "hireDeal" && (name != hireFile || owner != "run") {
					vs = append(vs, Violation{From: at(fn), Reason: "hireDeal." + owner + " is a second hire transaction; hireDeal.run in " + hireFile + " is the only one"})
				}
			}
			if name != hireNumberFile {
				ast.Inspect(decl, func(n ast.Node) bool {
					if x, ok := n.(*ast.BinaryExpr); ok && boundsHire(x) {
						vs = append(vs, Violation{From: at(x), Reason: owner + " holds a hire number against a game's last one; mapload.OwnHire and the hire rows say whose it is"})
					}
					return true
				})
			}
			if name == hireFile || !strings.HasPrefix(name, "pkg/game/") {
				continue
			}
			written := func(n ast.Node, lhs ast.Expr) {
				if what := hireCell(lhs); what != "" && !hireWriters[name+":"+owner] {
					vs = append(vs, Violation{From: at(n), Reason: owner + " writes a first-game hire " + what + "; hireDeal.run and hireProfile.endMission write the hires"})
				}
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.Ident:
					if (x.Name == "tavernHires" || x.Name == "bankHires") && !hireProfileFiles[name] {
						vs = append(vs, Violation{From: at(x), Reason: owner + " names a game's hire profile " + x.Name + "; hireProfile answers the game's own"})
					}
					if hireSlotNames[x.Name] {
						vs = append(vs, Violation{From: at(x), Reason: owner + " names the hire slot " + x.Name + "; hire slots are read through the hire rows"})
					}
				case *ast.IndexExpr:
					if isBank(x.X) && holdsHireSlot(x.Index) {
						vs = append(vs, Violation{From: at(x), Reason: owner + " indexes a hire slot of the bank; hire slots are read through the hire rows"})
					}
				case *ast.CallExpr:
					if lastName(x.Fun) == "CharacterRow" && !characterRows[name] {
						vs = append(vs, Violation{From: at(x), Reason: owner + " finds a character's row; guestSpec and hireBody do"})
					}
					if lastName(x.Fun) == "SetScenario" && len(x.Args) > 1 && holdsHireSlot(x.Args[1]) {
						vs = append(vs, Violation{From: at(x), Reason: owner + " sets a hire slot of the bank; hire slots are written through the hire rows"})
					}
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						written(x, lhs)
						if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok && sel.Sel.Name == "Hire" {
							vs = append(vs, Violation{From: at(x), Reason: owner + " sets Hire of a campaign actor spec; hireMembers builds every hire"})
						}
					}
				case *ast.IncDecStmt:
					written(x, x.X)
				case *ast.UnaryExpr:
					if what := hireCell(x.X); x.Op == token.AND && what != "" && !hireWriters[name+":"+owner] {
						vs = append(vs, Violation{From: at(x), Reason: owner + " takes a first-game hire " + what + "'s address; hireDeal.run is the hire transaction"})
					}
				case *ast.CompositeLit:
					if lastName(x.Type) == "hireRow" && !hireRowFiles[name] {
						vs = append(vs, Violation{From: at(x), Reason: owner + " makes a hire row; the rows of a game and of its mods are made in " + hireFile})
					}
					if lastName(x.Type) != "CampaignActorSpec" {
						return true
					}
					for _, e := range x.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							if key, ok := kv.Key.(*ast.Ident); ok && (key.Name == "Hire" || key.Name == "MercenaryType") {
								vs = append(vs, Violation{From: at(x), Reason: owner + " sets " + key.Name + " of a campaign actor spec; hireMembers builds every hire"})
							}
						}
					}
				}
				return true
			})
		}
	}
	return vs
}

// boundsHire reports a comparison of a hire number with the last number of a
// game's hires, 15 or 20, or the one after it.
func boundsHire(x *ast.BinaryExpr) bool {
	switch x.Op {
	case token.LSS, token.LEQ, token.GTR, token.GEQ:
	default:
		return false
	}
	named := func(e ast.Expr) bool {
		e = ast.Unparen(e)
		if call, ok := e.(*ast.CallExpr); ok {
			if len(call.Args) == 1 {
				e = ast.Unparen(call.Args[0])
			} else {
				e = call.Fun
			}
		}
		if call, ok := e.(*ast.CallExpr); ok {
			e = call.Fun
		}
		return hireNumberNames[lastName(e)]
	}
	last := func(e ast.Expr) bool {
		lit, ok := ast.Unparen(e).(*ast.BasicLit)
		return ok && (lit.Value == "15" || lit.Value == "16" || lit.Value == "20" || lit.Value == "21")
	}
	return named(x.X) && last(x.Y) || last(x.X) && named(x.Y)
}

// isBank reports whether e names a scenario bank.
func isBank(e ast.Expr) bool {
	if s, ok := ast.Unparen(e).(*ast.StarExpr); ok {
		e = s.X
	}
	return lastName(e) == "bank"
}

// hireCell names the first-game hire cell e is, the whole list or an element
// of it: a flag or a pool, "" for neither.
func hireCell(e ast.Expr) string {
	if ix, ok := ast.Unparen(e).(*ast.IndexExpr); ok {
		e = ix.X
	}
	if _, ok := ast.Unparen(e).(*ast.SelectorExpr); !ok {
		return ""
	}
	return map[string]string{"mercHired": "flag", "mercPool": "pool"}[lastName(e)]
}

// holdsHireSlot reports whether an index expression holds an integer
// literal in the hire slot range 511..571.
func holdsHireSlot(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.INT {
			if v, err := strconv.Atoi(lit.Value); err == nil && v >= 511 && v <= 571 {
				found = true
			}
		}
		return !found
	})
	return found
}
