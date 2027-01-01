package modrt

import (
	"errors"
	"fmt"
	"image"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

type drawName struct{ file, name string }
type drawCall struct {
	pair     *literalPair
	name     string
	pos      syntax.Position
	counted  argCount
	fault    string
	handler  string
	id       string
	supplied bool
	// returned marks the call a function gives back as it stands.
	returned bool
	write    *liveWrite
	setting  *settingUse
	// written is the call of ui as it stands in the script.
	written string
	// small is a small button, maySmall one that can be, and bound one that
	// changes a setting itself.
	small, maySmall, bound bool
}

// said is a fault of the call: one of a small button begins with the name the
// author wrote.
func (c drawCall) said(fault string) string {
	if fault == "" || !c.small || strings.HasPrefix(fault, c.written+": ") {
		return fault
	}
	return c.written + ": " + fault
}

// spoken is the name of the call for a message about the place it stands in.
func (c drawCall) spoken(name string) string {
	if c.written != "" && longName(c.written) == name {
		return c.written
	}
	return name
}

type eventRoot struct {
	drawName
	place callPlace
	input starlark.StringDict
}

// stateRead is a read of one name of memory. from is the way from the
// function's first parameter to the owner of .state, "$" for the parameter.
type stateRead struct {
	pos              syntax.Position
	param, from, key string
}

// broughtEvent is an event function of another file that load names in the main
// file, where nothing else names it.
type broughtEvent struct {
	drawName
	pos    syntax.Position
	as     string
	module string
}

// parameterPress is a handler the caller of a helper chooses.
const parameterPress = "?"

type literalPair struct {
	tier, material string
	unit           rules.UnitName
}
type pageItem struct {
	source, field, name string
	pair                *literalPair
}

// CheckPageItems names the words of the scripts the game does not know: unit
// answers for the name of a creature or a person, and drawn says whether an
// item has a picture; nil leaves the pictures unread.
func (r Result) CheckPageItems(book rules.ItemCatalogue, known func(field, word string) bool, unit func(rules.UnitName) error, drawn func(word string) bool) (issues, warnings []string) {
	for _, item := range r.pageItems {
		field := item.field
		blank := field == "icon" && drawn != nil && !drawn(item.name)
		switch field {
		case "name":
			warnings = append(warnings, item.source+": "+item.name)
			continue
		case setHireWord:
			continue
		case "slot", "tier", "material", "row":
			if book != nil && !book.KnownChoice(field, item.name) {
				warnings = append(warnings, fmt.Sprintf("%s: unknown %s %q", item.source, field, item.name))
			}
			continue
		case "pair":
			p := item.pair
			if book != nil && book.KnownChoice("row", item.name) && book.KnownChoice("tier", p.tier) && book.KnownChoice("material", p.material) && book.FindItem(item.name, p.tier, p.material) == "" {
				warnings = append(warnings, fmt.Sprintf("%s: no %s in tier %s and material %s", item.source, item.name, p.tier, p.material))
			}
			continue
		case "enchant_item", "enchanted", "enchant_choices":
			if book != nil && book.EffectKind(item.name) == 0 {
				message := fmt.Sprintf("%s: %s: unknown effect %q", item.source, field, item.name)
				if field == "enchant_item" {
					issues = append(issues, message)
				} else {
					warnings = append(warnings, message)
				}
			}
			continue
		case "spawn_unit", "cell":
			if err := unit(item.pair.unit); err != nil {
				issues = append(issues, fmt.Sprintf("%s: %s: %v", item.source, field, err))
			}
			continue
		case "cast_spell":
			if !known(field, item.name) {
				warnings = append(warnings, fmt.Sprintf("%s: %s: this game has no spell %q", item.source, field, item.name))
			}
			continue
		case "count_item", "has_room", "give_item", "take_item", "find_item", "icon":
			field = "item"
		}
		if book != nil && (item.field == "give_item" || item.field == "find_item" || item.field == "icon") {
			if missing, bare := book.MissingPair(item.name); missing && !blank {
				detail := ""
				if bare {
					detail = " (Common, None)"
				}
				warnings = append(warnings, fmt.Sprintf("%s: no pair for %q%s", item.source, item.name, detail))
				continue
			}
		}
		if known(field, item.name) {
			if blank {
				issues = append(issues, fmt.Sprintf("%s: item %q has no picture for icon=", item.source, item.name))
			}
			continue
		}
		message := fmt.Sprintf("%s: unknown %s %q", item.source, field, item.name)
		if item.field == "give_item" || item.field == "take_item" || item.field == "icon" {
			issues = append(issues, message)
		} else {
			warnings = append(warnings, message)
		}
	}
	return issues, warnings
}

// HoldsWords reports whether a script names an item, a kind or another word that
// only the data of the game can confirm.
func (r Result) HoldsWords() bool {
	return slices.ContainsFunc(r.pageItems, func(i pageItem) bool { return i.field != "name" && i.field != setHireWord })
}

// setHireWord is the field of the number a set_hire call names, empty for one
// the script works out.
const setHireWord = "set_hire number"

// MaySetHire reports whether a script calls set_hire for hire id, or for a
// number only the run knows.
func (r Result) MaySetHire(id int) bool {
	return slices.ContainsFunc(r.pageItems, func(i pageItem) bool {
		return i.field == setHireWord && (i.name == "" || i.name == strconv.Itoa(id))
	})
}

type drawChecks struct {
	words        []drawCall
	calls        map[drawName][]drawCall
	aliases      map[drawName]drawName
	handlers     map[drawName]bool
	common       drawName
	order        []drawName
	events       []eventRoot
	invalidPress map[syntax.Expr]bool
	iconSeen     map[syntax.Expr]bool
	buttons      map[string]image.Point
	press        pressRefs
	files        map[string]bool
	reads        map[drawName][]stateRead
	brought      []broughtEvent
	own          map[drawName]callShape
	bound        map[drawName]map[string]bool
	texts        *modTexts
}

func pageCallee(x syntax.Expr) string {
	switch v := x.(type) {
	case *syntax.Ident:
		return v.Name
	case *syntax.DotExpr:
		if id, ok := v.X.(*syntax.Ident); ok && id.Name == "ui" {
			return "ui." + v.Name.Name
		}
	}
	return ""
}

func elementArgument(c *syntax.CallExpr, name string, position int) syntax.Expr {
	for i, arg := range c.Args {
		if pair, ok := arg.(*syntax.BinaryExpr); ok && pair.Op == syntax.EQ {
			if pageCallee(pair.X) == name {
				return pair.Y
			}
		} else if i == position {
			return arg
		}
	}
	return nil
}

func doubleHint(x syntax.Expr) bool {
	c, ok := x.(*syntax.CallExpr)
	if !ok {
		return false
	}
	position := -1
	switch pageCallee(c.Fn) {
	case "ui.tip":
		return true
	case "ui.button":
		position = 3
	}
	tip := elementArgument(c, "tip", position)
	return tip != nil && pageCallee(tip) != "None"
}

func (d *drawChecks) literal(field string, word syntax.Expr) {
	if lit, ok := word.(*syntax.Literal); ok && lit.Token == syntax.STRING {
		d.words = append(d.words, drawCall{name: field, pos: syntax.Start(lit), id: lit.Value.(string)})
	}
}

func (d *drawChecks) findLiteral(x *syntax.CallExpr) {
	name := elementArgument(x, "name", 0)
	tier := elementArgument(x, "tier", 1)
	material := elementArgument(x, "material", 2)
	omitted := func(v syntax.Expr) bool { return v == nil || pageCallee(v) == "None" }
	if omitted(tier) && omitted(material) {
		d.literal("find_item", name)
		return
	}
	d.literal("row", name)
	d.literal("tier", tier)
	d.literal("material", material)
	lit, ok := name.(*syntax.Literal)
	if !ok || lit.Token != syntax.STRING {
		return
	}
	pair := &literalPair{tier: "Common", material: "None"}
	for i, v := range []syntax.Expr{tier, material} {
		if omitted(v) {
			continue
		}
		value, ok := v.(*syntax.Literal)
		if !ok || value.Token != syntax.STRING {
			return
		}
		if i == 0 {
			pair.tier = value.Value.(string)
		} else {
			pair.material = value.Value.(string)
		}
	}
	d.words = append(d.words, drawCall{name: "pair", pos: syntax.Start(x), id: lit.Value.(string), pair: pair})
}

// unitLiteral notes a unit named in quotes, with its tier when the script
// computes none.
func (d *drawChecks) unitLiteral(target drawName, name, tier syntax.Expr, known map[string]starlark.Value) {
	word, ok := starlark.AsString(writeLiteral(name, known))
	if name == nil || !ok {
		return
	}
	who := rules.UnitName{Name: word}
	if tier != nil && pageCallee(tier) != "None" {
		n, ok := writeLiteral(tier, known).(starlark.Int)
		if !ok {
			return
		}
		value, err := unitName(target.name, word, n)
		if err != nil {
			return
		}
		who = value
	}
	d.words = append(d.words, drawCall{name: target.name, handler: target.file, pos: syntax.Start(name), id: word, pair: &literalPair{unit: who}})
}

const numberFault, heroNote = "number", "hero note"

// heroLiteral notes a call at a unit of a party, which only heroes are in.
func (d *drawChecks) heroLiteral(target drawName, arg syntax.Expr) {
	if at, ok := arg.(*syntax.IndexExpr); ok {
		if of, ok := at.X.(*syntax.DotExpr); ok && of.Name.Name == "party" {
			d.words = append(d.words, drawCall{name: heroNote, handler: target.file, written: target.name, pos: syntax.Start(arg), id: target.name + ": a hero of the party is always refused"})
		}
	}
}

// numberLiteral notes a number the call does not take, from 1 to most.
func (d *drawChecks) numberLiteral(target drawName, x *syntax.CallExpr, name string, at int, most int64) {
	arg := elementArgument(x, name, at)
	n, ok := writeLiteral(arg, nil).(starlark.Int)
	if !ok {
		return
	}
	if v, fits := n.Int64(); !fits || v < 1 || v > most {
		d.words = append(d.words, drawCall{name: numberFault, handler: target.file, written: target.name, pos: syntax.Start(arg), id: outOfRange(target.name, name, 1, most).Error()})
	}
}

type wordSources map[string]string

func (s wordSources) of(expr syntax.Expr) string {
	switch x := expr.(type) {
	case *syntax.Ident:
		return s[x.Name]
	case *syntax.CallExpr:
		switch pageCallee(x.Fn) {
		case "find_item", "enchanted":
			return "item"
		case "enchant_choices", "item_rows", "item_tiers", "item_materials":
			return "choice"
		case "get_players":
			return "player"
		}
	case *syntax.IndexExpr:
		return s.of(x.X)
	case *syntax.DotExpr:
		if s.of(x.X) == "settings" {
			return ""
		}
		switch x.Name.Name {
		case "items", "pack", "worn":
			return "item"
		case "effects":
			if s.of(x.X) == "item" {
				return "item effect"
			}
		case "spells", "book":
			return "spell"
		case "stats":
			return "stat"
		case "skills":
			return "skill"
		case "hero", "enemy", "attacker", "target", "party", "targets", "unit":
			return "unit"
		case "settings":
			return "settings"
		}
	}
	return ""
}

func (s wordSources) bind(dst, src syntax.Expr) {
	if id, ok := dst.(*syntax.Ident); ok {
		s[id.Name] = s.of(src)
	}
}

func (d *drawChecks) comparison(s wordSources, field, word syntax.Expr) {
	x, ok := field.(*syntax.DotExpr)
	if !ok {
		return
	}
	switch source := s.of(x.X); x.Name.Name {
	case "kind", "type":
		if source == "unit" {
			d.literal(x.Name.Name, word)
		} else if source == "item" && x.Name.Name == "kind" {
			d.literal("item kind", word)
		}
	case "word":
		if source == "spell" || source == "item" {
			d.literal(source, word)
		}
	case "spell", "effect":
		if source == "event" {
			d.literal("spell", word)
		}
	}
}

func firstParam(v *syntax.DefStmt) (*syntax.Ident, bool) {
	if len(v.Params) == 0 {
		return nil, false
	}
	id, ok := v.Params[0].(*syntax.Ident)
	return id, ok
}

// statePath follows fields from a name in paths; "" is a value nobody knows.
func statePath(paths map[string]string, x syntax.Expr) string {
	switch v := x.(type) {
	case *syntax.Ident:
		return paths[v.Name]
	case *syntax.ParenExpr:
		return statePath(paths, v.X)
	case *syntax.DotExpr:
		if from := statePath(paths, v.X); from != "" {
			return from + "." + v.Name.Name
		}
	}
	return ""
}

func (d *drawChecks) findBrought(f *syntax.File) {
	used := map[string]bool{}
	names := map[*syntax.Ident]bool{}
	syntax.Walk(f, func(node syntax.Node) bool {
		switch x := node.(type) {
		case *syntax.LoadStmt:
			return false
		case *syntax.DotExpr:
			names[x.Name] = true
		case *syntax.CallExpr:
			for _, arg := range x.Args {
				if pair, ok := arg.(*syntax.BinaryExpr); ok && pair.Op == syntax.EQ {
					if id, ok := pair.X.(*syntax.Ident); ok {
						names[id] = true
					}
				}
			}
		case *syntax.Ident:
			used[x.Name] = used[x.Name] || !names[x]
		}
		return true
	})
	for _, s := range f.Stmts {
		if v, ok := s.(*syntax.LoadStmt); ok {
			for i, id := range v.To {
				if strings.HasPrefix(id.Name, "on_") && !used[id.Name] {
					module := v.Module.Value.(string)
					d.brought = append(d.brought, broughtEvent{drawName{path.Clean(module), v.From[i].Name}, id.NamePos, id.Name, module})
				}
			}
		}
	}
}

func (d *drawChecks) read(f *syntax.File, main bool) error {
	if main {
		d.findBrought(f)
	}
	if d.calls == nil {
		d.calls = map[drawName][]drawCall{}
		d.aliases = map[drawName]drawName{}
		d.handlers = map[drawName]bool{}
		d.files = map[string]bool{}
		d.reads = map[drawName][]stateRead{}
		d.own = map[drawName]callShape{}
		d.bound = map[drawName]map[string]bool{}
	}
	constants := map[string]syntax.Expr{}
	literals := map[string]starlark.Value{}
	for _, s := range f.Stmts {
		file := syntax.Start(s).Filename()
		d.files[file] = true
		switch v := s.(type) {
		case *syntax.LoadStmt:
			for i, id := range v.To {
				d.aliases[drawName{file, id.Name}] = drawName{path.Clean(v.Module.Value.(string)), v.From[i].Name}
			}
		case *syntax.AssignStmt:
			if id, ok := v.LHS.(*syntax.Ident); ok {
				constants[id.Name] = v.RHS
				literals[id.Name] = writeLiteral(v.RHS, literals)
				if name := pageCallee(v.RHS); name != "" {
					d.aliases[drawName{file, id.Name}] = drawName{file, name}
				} else {
					d.handlers[drawName{file, id.Name}] = false
				}
			}
		}
	}
	for _, stmt := range f.Stmts {
		if v, ok := stmt.(*syntax.DefStmt); ok {
			key := drawName{v.Name.NamePos.Filename(), v.Name.Name}
			d.order = append(d.order, key)
			d.own[key] = defShape(v)
			boundNames := map[string]bool{}
			d.bound[key] = boundNames
			d.handlers[key] = false
			for _, param := range v.Params {
				if pair, ok := param.(*syntax.BinaryExpr); ok {
					collectBinding(pair.X, boundNames)
				} else {
					collectBinding(param, boundNames)
				}
			}
			if len(v.Params) == 1 {
				_, d.handlers[key] = v.Params[0].(*syntax.Ident)
			}
			var invalid error
			values := map[string]syntax.Expr{}
			known := maps.Clone(literals)
			for _, param := range v.Params {
				if id, ok := param.(*syntax.Ident); ok {
					values[id.Name] = id
					delete(known, id.Name)
				}
			}
			_, event := eventByName(key.name)
			sources := wordSources{}
			if id, ok := firstParam(v); ok && event {
				sources[id.Name] = "event"
			}
			paths := map[string]string{}
			param := ""
			if id, ok := firstParam(v); ok {
				param = id.Name
				paths[param] = "$"
			}
			bound := map[int]func(){}
			returned := map[syntax.Expr]bool{}
			depth := 0
			outer := map[int]wordSources{}
			syntax.Walk(v, func(node syntax.Node) bool {
				if node == nil {
					if before := outer[depth]; before != nil {
						sources = before
						delete(outer, depth)
					}
					if bind := bound[depth]; bind != nil {
						bind()
						delete(bound, depth)
					}
					depth--
					return false
				}
				depth++
				switch x := node.(type) {
				case *syntax.Comprehension:
					outer[depth] = sources
					sources = maps.Clone(sources)
					for _, clause := range x.Clauses {
						if loop, ok := clause.(*syntax.ForClause); ok {
							sources.bind(loop.Vars, loop.X)
							collectBinding(loop.Vars, boundNames)
							if id, ok := loop.Vars.(*syntax.Ident); ok {
								delete(known, id.Name)
								delete(paths, id.Name)
							}
						}
					}
				case *syntax.ForStmt:
					sources.bind(x.Vars, x.X)
					collectBinding(x.Vars, boundNames)
					if id, ok := x.Vars.(*syntax.Ident); ok {
						delete(known, id.Name)
						delete(paths, id.Name)
					}
				case *syntax.ReturnStmt:
					returned[x.Result] = true
				case *syntax.BinaryExpr:
					if x.Op == syntax.EQL || x.Op == syntax.NEQ {
						d.comparison(sources, x.X, x.Y)
						d.comparison(sources, x.Y, x.X)
					}
				case *syntax.DotExpr:
					d.press.noteName(key, x, sources.of(x.X))
					if from, ok := strings.CutSuffix(statePath(paths, x.X), ".state"); ok {
						d.reads[key] = append(d.reads[key], stateRead{x.Name.NamePos, param, from, x.Name.Name})
					}
					if event && x.Name.Name == "lines" && sources.of(x.X) == "item" {
						d.words = append(d.words, drawCall{name: "name", pos: x.Name.NamePos, id: "item lines differ by language: use word in an event"})
					}
					if event && x.Name.Name == "name" {
						if err := shownName(sources.of(x.X)); err != nil {
							d.words = append(d.words, drawCall{name: "name", pos: x.Name.NamePos, id: err.Error()})
						}
					}
				case *syntax.AssignStmt:
					collectBinding(x.LHS, boundNames)
					sources.bind(x.LHS, x.RHS)
					if id, ok := x.LHS.(*syntax.Ident); ok {
						values[id.Name] = x.RHS
						from := ""
						if depth == 2 {
							from = statePath(paths, x.RHS)
						}
						bound[depth] = func() { paths[id.Name] = from }
						if depth == 2 {
							known[id.Name] = writeLiteral(x.RHS, known)
						} else {
							delete(known, id.Name)
						}
					}
				case *syntax.CallExpr:
					call := drawCall{name: pageCallee(x.Fn), pos: syntax.Start(x), counted: countArgs(x)}
					call.name = localCallee(call.name, values)
					if values[call.name] != nil {
						call.name = ""
					}
					call.returned = returned[x]
					written := d.alias(drawName{key.file, call.name}).name
					target := d.target(drawName{key.file, call.name})
					if target.file == key.file {
						call.name = target.name
					}
					if strings.HasPrefix(written, "ui.") {
						call.written = written
					}
					if short, ok := shortForms[strings.TrimPrefix(written, "ui.")]; ok && call.written != "" {
						x, call.fault = short.long(x)
					}
					var word syntax.Expr
					switch target.name {
					case "modify_state", "set_state", "set_setting":
						call.write = readWrite(target.name, x, known)
					case "change", "ui.check", "ui.slider", "ui.number", "ui.select", "ui.radio", "ui.set":
						call.setting = readSetting(target.name, x, known)
					case "modify_skill":
						word = elementArgument(x, "skill", 1)
					case "modify_stat":
						word = elementArgument(x, "stat", 1)
					case "give_experience":
						word = elementArgument(x, "skill", 2)
					case "item_rows":
						d.literal("slot", elementArgument(x, "slot", 0))
					case "item_tiers", "item_materials":
						d.literal("row", elementArgument(x, "row", 0))
						if target.name == "item_materials" {
							d.literal("tier", elementArgument(x, "tier", 1))
						}
					case "tr":
						d.textCheck(target, x, known)
					case "find_item":
						d.findLiteral(x)
					case "spawn_unit":
						d.unitLiteral(target, elementArgument(x, "name", 0), elementArgument(x, "tier", 4), known)
					case "cell":
						d.unitLiteral(target, elementArgument(x, "who", 2), nil, known)
					case "set_relation":
						arg := elementArgument(x, "relation", 2)
						if id, ok := starlark.AsString(writeLiteral(arg, known)); ok {
							d.words = append(d.words, drawCall{name: target.name, handler: target.file, pos: syntax.Start(arg), id: id})
						}
					case "set_hire":
						number := drawCall{name: setHireWord, handler: target.file, pos: call.pos}
						if v, ok := writeLiteral(elementArgument(x, "id", 0), known).(starlark.Int); ok {
							number.id = v.String()
						}
						d.words = append(d.words, number)
						arg := elementArgument(x, "level", 2)
						if v := writeLiteral(arg, nil); v != nil {
							if _, err := hireLevel(v); err != nil {
								d.words = append(d.words, drawCall{name: target.name, handler: target.file, pos: syntax.Start(arg), id: err.Error()})
							}
						}
					case "enchant_choices":
						word = elementArgument(x, "replace", 1)
					case "enchanted", "enchant_item":
						at := 1
						if target.name == "enchant_item" {
							at++
						}
						word = elementArgument(x, "effect", at)
						d.literal(target.name, elementArgument(x, "replace", at+2))
					case "give_item", "take_item", "count_item", "has_room":
						word = elementArgument(x, "name", 1)
						if target.name == "give_item" || target.name == "take_item" {
							d.numberLiteral(target, x, "count", 2, mostItems)
						}
					case "remove_unit":
						d.heroLiteral(target, elementArgument(x, "unit", 0))
					case "deal_damage":
						d.numberLiteral(target, x, "amount", 1, mostHarm)
						arg := elementArgument(x, "kind", 3)
						if id, ok := starlark.AsString(writeLiteral(arg, known)); ok {
							d.words = append(d.words, drawCall{name: target.name, handler: target.file, pos: syntax.Start(arg), id: id})
						}
					case "cast_spell":
						d.numberLiteral(target, x, "power", 3, mostPower)
						arg := elementArgument(x, "spell", 1)
						if id, ok := starlark.AsString(writeLiteral(arg, known)); ok {
							at := elementArgument(x, "target", 2)
							if p, ok := at.(*syntax.ParenExpr); ok {
								at = p.X
							}
							_, cell := at.(*syntax.TupleExpr)
							if atUnit, err := rules.ScriptSpell(id); err == nil && atUnit && cell {
								d.words = append(d.words, drawCall{name: numberFault, handler: target.file, written: target.name, pos: syntax.Start(arg),
									id: fmt.Sprintf("%s: %s needs a unit as its target", target.name, id)})
							} else {
								d.words = append(d.words, drawCall{name: target.name, handler: target.file, pos: syntax.Start(arg), id: id})
							}
						}
					case "order_unit":
						arg := elementArgument(x, "order", 1)
						at := elementArgument(x, "target", 2)
						aimed := at != nil
						if p, ok := at.(*syntax.ParenExpr); ok {
							at = p.X
						}
						if aimed && pageCallee(at) == "None" {
							aimed = false
						}
						if id, ok := starlark.AsString(writeLiteral(arg, nil)); ok {
							_, cell := at.(*syntax.TupleExpr)
							if fault := orderFault(target.name, id, aimed, cell); fault != "" {
								d.words = append(d.words, drawCall{name: numberFault, handler: target.file, written: target.name, pos: syntax.Start(arg), id: fault})
							}
						}
					case "get_units":
						d.numberLiteral(target, x, "reach", 1, farthest)
					}
					d.literal(target.name, word)
					if arg := elementArgument(x, "on_press", -1); arg != nil {
						call.supplied = true
						call.handler = localCallee(pageCallee(arg), values)
						if id, ok := values[call.handler].(*syntax.Ident); ok && id.Name == call.handler {
							call.handler = parameterPress
						}
						if call.handler == "" && (call.name == "ui.button" || call.name == "ui.list") {
							if d.invalidPress == nil {
								d.invalidPress = map[syntax.Expr]bool{}
							}
							d.invalidPress[arg] = true
						}
					}
					if call.name == "ui.button" {
						if id, ok := elementArgument(x, "id", 0).(*syntax.Literal); ok && id.Token == syntax.STRING {
							call.id = id.Value.(string)
						}
						if !call.supplied && elementArgument(x, "on_press", 5) != nil {
							call.fault = badPress
						}
						style := elementArgument(x, "style", 4)
						if id, ok := style.(*syntax.Ident); ok {
							if v := values[id.Name]; v != nil {
								style = v
							} else if v := constants[id.Name]; v != nil {
								style = v
							}
						}
						d.buttonCheck(x, &call, constants, values, style, known)
						if lit, ok := style.(*syntax.Literal); ok && lit.Token == syntax.STRING {
							if _, err := buttonStyle(starlark.String(lit.Value.(string))); err != nil {
								invalid = syntax.Error{Pos: call.pos, Msg: err.Error()}
							}
						}
					}
					if call.name == "ui.tip" && len(x.Args) > 0 {
						child := x.Args[0]
						if id, ok := child.(*syntax.Ident); ok {
							child = values[id.Name]
						}
						if doubleHint(child) {
							call.fault = duplicateTip
						}
					}
					d.calls[key] = append(d.calls[key], call)
				}
				return invalid == nil
			})
			if invalid != nil {
				return invalid
			}
		}
	}
	return nil
}

func localCallee(name string, values map[string]syntax.Expr) string {
	for n := 0; n < len(values); n++ {
		next := pageCallee(values[name])
		if next == "" || name == next {
			break
		}
		name = next
	}
	return name
}

// target is what a name calls: a short form of ui is the call it stands for.
func (d *drawChecks) target(key drawName) drawName {
	key = d.alias(key)
	key.name = longName(key.name)
	return key
}

// alias is the name behind the other names a script gave it.
func (d *drawChecks) alias(key drawName) drawName {
	for n := 0; n < len(d.aliases); n++ {
		next, ok := d.aliases[key]
		if !ok {
			break
		}
		key = next
	}
	return key
}

type liveWrite struct {
	name  string
	value starlark.Value
	hero  bool
}

func writeLiteral(expr syntax.Expr, known map[string]starlark.Value) starlark.Value {
	switch x := expr.(type) {
	case *syntax.Literal:
		switch v := x.Value.(type) {
		case int64:
			return starlark.MakeInt64(v)
		case string:
			return starlark.String(v)
		}
	case *syntax.Ident:
		switch x.Name {
		case "True", "False":
			return starlark.Bool(x.Name == "True")
		case "None":
			return starlark.None
		}
		return known[x.Name]
	case *syntax.ParenExpr:
		return writeLiteral(x.X, known)
	case *syntax.UnaryExpr:
		if n, ok := writeLiteral(x.X, known).(starlark.Int); ok && x.Op != syntax.NOT {
			v, _ := starlark.Unary(x.Op, n)
			return v
		}
	case *syntax.BinaryExpr:
		switch x.Op {
		case syntax.PLUS, syntax.MINUS, syntax.STAR, syntax.SLASHSLASH, syntax.PERCENT:
			a, left := writeLiteral(x.X, known).(starlark.Int)
			b, right := writeLiteral(x.Y, known).(starlark.Int)
			if left && right {
				if v, err := starlark.Binary(x.Op, a, b); err == nil {
					if _, fits := v.(starlark.Int).Int64(); fits {
						return v
					}
				}
			}
		}
	}
	return nil
}

func readWrite(call string, x *syntax.CallExpr, known map[string]starlark.Value) *liveWrite {
	name, ok := starlark.AsString(writeLiteral(elementArgument(x, "name", 0), known))
	if !ok {
		return nil
	}
	arg := "value"
	if call == "modify_state" {
		arg = "amount"
	}
	hero := elementArgument(x, "hero", 2)
	return &liveWrite{name, writeLiteral(elementArgument(x, arg, 1), known), hero != nil && writeLiteral(hero, known) != starlark.None}
}

func readSetting(call string, x *syntax.CallExpr, known map[string]starlark.Value) *settingUse {
	key, ok := starlark.AsString(writeLiteral(elementArgument(x, "", 0), known))
	if !ok {
		return nil
	}
	use := &settingUse{key: key, labels: -1}
	second := elementArgument(x, "", 1)
	switch call {
	case "change", "ui.set":
		use.value = writeLiteral(second, known)
	case "ui.select", "ui.radio":
		if list, ok := second.(*syntax.ListExpr); ok {
			use.labels = len(list.List)
		}
	}
	return use
}

// builtin is the call of the game callee names, "" for a name the scripts bind.
func (d *drawChecks) builtin(callee drawName) string {
	if _, own := d.handlers[callee]; own || !d.files[callee.file] {
		return ""
	}
	return callee.name
}

// readScope says whether the memory at from is that of a unit, for a function
// the game calls in place; input holds the fields of an event.
func readScope(place callPlace, input starlark.StringDict, from string) (hero, known bool) {
	field := strings.TrimPrefix(from, "$.")
	switch {
	case from == "$":
		return false, true
	case input != nil:
		_, unit := input[field].(*unitRecord)
		return true, unit
	case place != inDrawing && field == "view":
		return false, true
	}
	return true, field == "hero" || place != inDrawing && field == "view.hero"
}

// check says why the write cannot stand; seen has a bit for each place its
// function is reached in.
func (w liveWrite) check(call string, fields []rules.LiveField, seen uint32) string {
	const between = 1 << inBetween
	state := call != "set_setting"
	i := slices.IndexFunc(fields, func(f rules.LiveField) bool { return f.State == state && f.Key == w.name })
	if i < 0 {
		kind := "state"
		if !state {
			kind = "live setting"
		}
		return fmt.Sprintf("unknown %s %q", kind, w.name)
	}
	f := boundSetting{LiveField: fields[i]}
	switch {
	case f.Hero && !w.hero:
		return fmt.Sprintf("%q needs hero=", w.name)
	case !f.Hero && w.hero:
		return fmt.Sprintf("%q takes no hero", w.name)
	case f.Mission && seen == 1<<inTownPress:
		return fmt.Sprintf("cannot write mission state %q in town", w.name)
	case f.Mission && seen&between != 0 && seen&^(between|1<<inTownPress) == 0:
		return fmt.Sprintf("%q: %s", w.name, memoryOver)
	case call == "modify_state":
		if f.Boolean || len(f.Choices) != 0 {
			return fmt.Sprintf("%q needs integer state", w.name)
		}
		if w.value != nil {
			n, integer := w.value.(starlark.Int)
			span := int64(f.Max) - int64(f.Min)
			if integer {
				if delta, fits := n.Int64(); fits && delta >= -span && delta <= span {
					return ""
				}
			}
			return fmt.Sprintf("invalid amount %s for %q", w.value, w.name)
		}
	case w.value != nil:
		if _, ok := f.value(w.value); !ok {
			return fmt.Sprintf("invalid value %s for %q", w.value, w.name)
		}
	}
	return ""
}

// errors names the mistakes of a mod's scripts: faults stop the check, notes
// are its warnings.
func (d *drawChecks) errors(modID string, pages []registration, fields []rules.LiveField, items *[]pageItem) (faults, notes []string) {
	for _, word := range d.words {
		source := fmt.Sprintf("%s/%s", modID, word.pos)
		if word.written != "" {
			source += ": " + word.written
		}
		var err error
		switch word.name {
		case "icon":
			switch size, held := d.buttons[word.id]; {
			case !mod.PictureWord(word.id):
				*items = append(*items, pageItem{source, word.name, word.id, word.pair})
			case len(pages) > 0:
				if fault := buttonPictureFault(word.id, size, held); fault != "" {
					err = errors.New(fault)
				}
			}
		case "modify_stat":
			_, err = statField(word.id)
		case "spawn_unit", "cell":
			// A script may call a function of its own cell.
			if _, own := d.handlers[drawName{word.handler, word.name}]; !own {
				*items = append(*items, pageItem{source, word.name, word.id, word.pair})
			}
		case textFault, textNote:
			if _, own := d.handlers[drawName{word.handler, "tr"}]; own {
			} else if word.name == textNote {
				notes = append(notes, source+": "+word.id)
			} else {
				err = errors.New(word.id)
			}
		case heroNote:
			if _, own := d.handlers[drawName{word.handler, word.written}]; !own {
				notes = append(notes, source+": "+word.id)
			}
		case numberFault:
			if _, own := d.handlers[drawName{word.handler, word.written}]; !own {
				faults = append(faults, fmt.Sprintf("%s/%s: %s", modID, word.pos, word.id))
			}
		case "set_relation":
			if _, own := d.handlers[drawName{word.handler, word.name}]; !own {
				_, err = relationWord(word.id)
			}
		case "deal_damage":
			if _, own := d.handlers[drawName{word.handler, word.name}]; !own {
				_, err = harmKind(word.id)
			}
		case "cast_spell":
			if _, own := d.handlers[drawName{word.handler, word.name}]; !own {
				if _, err = rules.ScriptSpell(word.id); err == nil {
					*items = append(*items, pageItem{source, word.name, word.id, word.pair})
				}
			}
		case setHireWord:
			if _, own := d.handlers[drawName{word.handler, "set_hire"}]; !own {
				*items = append(*items, pageItem{source, word.name, word.id, word.pair})
			}
		case "set_hire":
			if _, own := d.handlers[drawName{word.handler, word.name}]; !own {
				err = errors.New(word.id)
			}
		case "enchant_choices", "enchanted", "enchant_item", "give_item", "take_item", "count_item", "has_room", "find_item", "row", "tier", "material", "slot", "pair", "item", "item kind", "spell", "kind", "type", "name":
			*items = append(*items, pageItem{source, word.name, word.id, word.pair})
		default:
			_, err = skillField(word.id)
		}
		if err != nil {
			faults = append(faults, fmt.Sprintf("%s: %v", source, err))
		}
	}
	note := func(to *[]string, pos syntax.Position, text string) {
		if line := fmt.Sprintf("%s/%s: %s", modID, pos, text); !slices.Contains(*to, line) {
			*to = append(*to, line)
		}
	}
	readsOf := func(root drawName, place callPlace, input starlark.StringDict) {
		for _, r := range d.reads[root] {
			hero, known := readScope(place, input, r.from)
			i := slices.IndexFunc(fields, func(f rules.LiveField) bool { return f.State && f.Key == r.key })
			switch {
			case !known || i < 0 || fields[i].Hero == hero:
			case !hero:
				note(&faults, r.pos, fmt.Sprintf("state %q has scope \"hero\": read it from the .state of a unit", r.key))
			default:
				scope := "campaign"
				if fields[i].Mission {
					scope = "mission"
				}
				note(&faults, r.pos, fmt.Sprintf("state %q has scope %q: read it as %s.state.%s", r.key, scope, r.param, r.key))
			}
		}
	}
	// seen has a bit for each place a function is reached in. One more for each
	// press tells apart the windows that draw it.
	seen := map[drawName]uint32{}
	var walk func(key drawName, place, press callPlace)
	handle := func(handler drawName, press callPlace) {
		walk(handler, press, press)
		if d.handlers[handler] {
			readsOf(handler, press, nil)
		}
		for _, c := range d.calls[handler] {
			name := d.builtin(d.target(drawName{handler.file, c.name}))
			if r := callRules[name].at[press]; c.returned && r.kind == unanswered {
				note(&notes, c.pos, r.line(c.spoken(name)))
			}
		}
	}
	walk = func(key drawName, place, press callPlace) {
		bits := uint32(1) << place
		visit := bits
		if place == inDrawing {
			visit = 1 << (callPlaces + press)
		}
		if seen[key]&visit != 0 {
			return
		}
		seen[key] |= bits | visit
		for _, c := range d.calls[key] {
			callee := d.target(drawName{key.file, c.name})
			name := d.builtin(callee)
			r := callRules[name].at[place]
			switch r.kind {
			case refused:
				note(&faults, c.pos, r.line(c.spoken(name)))
			case warned, declined:
				note(&notes, c.pos, r.line(c.spoken(name)))
			}
			if place != inDrawing {
				walk(callee, place, press)
				continue
			}
			if (name == "ui.button" || name == "ui.list") && !c.bound {
				handler := d.common
				if c.supplied {
					handler = d.target(drawName{key.file, c.handler})
				}
				handle(handler, press)
				if c.supplied {
					fits, known := d.handlers[handler]
					if handler.name == "" || handler.name == "None" || handler.name == "True" || handler.name == "False" || known && !fits || handler.name != "ui.close" && strings.HasPrefix(handler.name, "ui.") {
						c.fault = badPress
					}
				} else if name == "ui.button" && d.common.name == "" && c.fault == "" {
					c.fault = noPress
					if c.id != "" {
						c.fault = fmt.Sprintf("%q: %s", c.id, noPress)
					}
				}
			}
			if c.fault != "" && r.kind != refused {
				note(&faults, c.pos, c.said(c.fault))
			}
			walk(callee, place, press)
		}
	}
	for _, p := range pages {
		root := drawName{p.fn.Position().Filename(), p.fn.Name()}
		walk(root, inDrawing, pressPlace(p.entry.Place))
		for _, c := range d.calls[root] {
			name := d.builtin(d.target(drawName{root.file, c.name}))
			if modui.IsCorner(p.entry.Place) && c.returned && strings.HasPrefix(name, "ui.") && !(name == "ui.button" && c.maySmall) {
				note(&faults, c.pos, cornerFill(p.entry.Place))
			}
		}
		readsOf(root, inDrawing, nil)
	}
	for _, root := range d.events {
		walk(root.drawName, root.place, root.place)
		readsOf(root.drawName, root.place, root.input)
	}
	// stands reports whether a call may stand in a place its function is
	// reached in.
	stands := func(key drawName, name string) bool {
		for place := range callPlaces {
			if seen[key]&(1<<place) != 0 && callRules[name].at[place].kind == works {
				return true
			}
		}
		return seen[key] == 0
	}
	for _, key := range d.order {
		for _, c := range d.calls[key] {
			target := d.target(drawName{key.file, c.name})
			if name := d.builtin(target); c.setting != nil && name != "" && stands(key, name) {
				var s *boundSetting
				if i := slices.IndexFunc(fields, func(f rules.LiveField) bool { return !f.State && f.Key == c.setting.key }); i >= 0 {
					s = &boundSetting{LiveField: fields[i]}
				}
				if why := c.setting.reason(name, s); why != "" {
					fault := c.spoken(name) + ": " + why
					to := &notes
					if name == "ui.button" {
						to = &faults
					}
					note(to, c.pos, fault)
				}
			}
			if c.write == nil || seen[key]&(1<<inDrawing) != 0 {
				continue
			}
			if fault := c.write.check(target.name, fields, seen[key]); fault != "" {
				faults = append(faults, fmt.Sprintf("%s/%s: %s: %s", modID, c.pos, target.name, fault))
			}
		}
	}
	for _, b := range d.brought {
		if d.handlers[d.target(b.drawName)] {
			note(&notes, b.pos, fmt.Sprintf("%s came by load and never runs. Write load(%q, _%s=%q) and then %s = _%s", b.as, b.module, b.as, b.name, b.as, b.as))
		}
	}
	// The counts come last: a call that already has a fault keeps that one line.
	for _, key := range d.order {
		for _, c := range d.calls[key] {
			at := fmt.Sprintf("%s/%s: ", modID, c.pos)
			told := slices.ContainsFunc(faults, func(line string) bool { return strings.HasPrefix(line, at) })
			if fault := d.argFault(key, c.counted); fault != "" && !told {
				note(&faults, c.pos, fault)
			}
		}
	}
	return faults, notes
}
