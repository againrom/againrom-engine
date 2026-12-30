package modrt

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"againrom/pkg/rules"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

type drawName struct{ file, name string }
type drawCall struct {
	pair     *literalPair
	name     string
	pos      syntax.Position
	fault    string
	handler  string
	id       string
	supplied bool
}

// parameterPress is a handler the caller of a helper chooses.
const parameterPress = "?"

type literalPair struct{ tier, material string }
type pageItem struct {
	source, field, name string
	pair                *literalPair
}

func (r Result) CheckPageItems(book rules.ItemCatalogue, known func(field, word string) bool) (issues, warnings []string) {
	for _, item := range r.pageItems {
		field := item.field
		switch field {
		case "name":
			warnings = append(warnings, item.source+": "+item.name)
			continue
		case "slot", "tier", "material", "row":
			if !book.KnownChoice(field, item.name) {
				warnings = append(warnings, fmt.Sprintf("%s: unknown %s %q", item.source, field, item.name))
			}
			continue
		case "pair":
			p := item.pair
			if book.KnownChoice("row", item.name) && book.KnownChoice("tier", p.tier) && book.KnownChoice("material", p.material) && book.FindItem(item.name, p.tier, p.material) == "" {
				warnings = append(warnings, fmt.Sprintf("%s: no %s in tier %s and material %s", item.source, item.name, p.tier, p.material))
			}
			continue
		case "count_item", "give_item", "find_item":
			field = "item"
		}
		if book != nil && (item.field == "give_item" || item.field == "find_item") {
			if missing, bare := book.MissingPair(item.name); missing {
				detail := ""
				if bare {
					detail = " (Common, None)"
				}
				warnings = append(warnings, fmt.Sprintf("%s: no pair for %q%s", item.source, item.name, detail))
				continue
			}
		}
		if known(field, item.name) {
			continue
		}
		message := fmt.Sprintf("%s: unknown %s %q", item.source, field, item.name)
		if item.field == "give_item" {
			issues = append(issues, message)
		} else {
			warnings = append(warnings, message)
		}
	}
	return issues, warnings
}

type drawChecks struct {
	words        []drawCall
	calls        map[drawName][]drawCall
	aliases      map[drawName]drawName
	handlers     map[drawName]bool
	common       bool
	invalidPress map[syntax.Expr]bool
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

type wordSources map[string]string

func (s wordSources) of(expr syntax.Expr) string {
	switch x := expr.(type) {
	case *syntax.Ident:
		return s[x.Name]
	case *syntax.CallExpr:
		switch pageCallee(x.Fn) {
		case "find_item":
			return "item"
		case "item_rows", "item_tiers", "item_materials":
			return "choice"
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
	}
}

func (d *drawChecks) read(f *syntax.File) error {
	if d.calls == nil {
		d.calls = map[drawName][]drawCall{}
		d.aliases = map[drawName]drawName{}
		d.handlers = map[drawName]bool{}
	}
	constants := map[string]syntax.Expr{}
	for _, s := range f.Stmts {
		file := syntax.Start(s).Filename()
		switch v := s.(type) {
		case *syntax.LoadStmt:
			for i, id := range v.To {
				d.aliases[drawName{file, id.Name}] = drawName{v.Module.Value.(string), v.From[i].Name}
			}
		case *syntax.AssignStmt:
			if id, ok := v.LHS.(*syntax.Ident); ok {
				constants[id.Name] = v.RHS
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
			d.handlers[key] = false
			if len(v.Params) == 1 {
				_, d.handlers[key] = v.Params[0].(*syntax.Ident)
			}
			var invalid error
			values := map[string]syntax.Expr{}
			for _, param := range v.Params {
				if id, ok := param.(*syntax.Ident); ok {
					values[id.Name] = id
				}
			}
			_, event := eventByName(key.name)
			sources := wordSources{}
			depth := 0
			outer := map[int]wordSources{}
			syntax.Walk(v, func(node syntax.Node) bool {
				if node == nil {
					if before := outer[depth]; before != nil {
						sources = before
						delete(outer, depth)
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
						}
					}
				case *syntax.ForStmt:
					sources.bind(x.Vars, x.X)
				case *syntax.BinaryExpr:
					if x.Op == syntax.EQL || x.Op == syntax.NEQ {
						d.comparison(sources, x.X, x.Y)
						d.comparison(sources, x.Y, x.X)
					}
				case *syntax.DotExpr:
					if event && x.Name.Name == "lines" && sources.of(x.X) == "item" {
						d.words = append(d.words, drawCall{name: "name", pos: x.Name.NamePos, id: "item lines differ by language: use word in an event"})
					}
					if event && x.Name.Name == "name" {
						if err := shownName(sources.of(x.X)); err != nil {
							d.words = append(d.words, drawCall{name: "name", pos: x.Name.NamePos, id: err.Error()})
						}
					}
				case *syntax.AssignStmt:
					sources.bind(x.LHS, x.RHS)
					if id, ok := x.LHS.(*syntax.Ident); ok {
						values[id.Name] = x.RHS
					}
				case *syntax.CallExpr:
					call := drawCall{name: pageCallee(x.Fn), pos: syntax.Start(x)}
					call.name = localCallee(call.name, values)
					target := d.target(drawName{key.file, call.name})
					if target.file == key.file {
						call.name = target.name
					}
					var word syntax.Expr
					switch target.name {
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
					case "find_item":
						d.findLiteral(x)
					case "give_item", "count_item":
						word = elementArgument(x, "name", 1)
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
							style = values[id.Name]
							if style == nil {
								style = constants[id.Name]
							}
						}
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

func (d *drawChecks) target(key drawName) drawName {
	for n := 0; n < len(d.aliases); n++ {
		next, ok := d.aliases[key]
		if !ok {
			break
		}
		key = next
	}
	return key
}

func (d *drawChecks) errors(mod string, pages []registration, items *[]pageItem) []string {
	var out []string
	for _, word := range d.words {
		source := fmt.Sprintf("%s/%s", mod, word.pos)
		var err error
		switch word.name {
		case "modify_stat":
			_, err = statField(word.id)
		case "give_item", "count_item", "find_item", "row", "tier", "material", "slot", "pair", "item", "item kind", "spell", "kind", "type", "name":
			*items = append(*items, pageItem{source, word.name, word.id, word.pair})
		default:
			_, err = skillField(word.id)
		}
		if err != nil {
			out = append(out, fmt.Sprintf("%s: %v", source, err))
		}
	}
	seen := map[drawName]bool{}
	var walk func(drawName)
	walk = func(key drawName) {
		if seen[key] {
			return
		}
		seen[key] = true
		for _, c := range d.calls[key] {
			callee := d.target(drawName{key.file, c.name})
			if callee.name == "ui.button" || callee.name == "ui.list" {
				if c.supplied {
					handler := d.target(drawName{key.file, c.handler})
					fits, known := d.handlers[handler]
					if handler.name == "" || handler.name == "None" || handler.name == "True" || handler.name == "False" || known && !fits || handler.name != "ui.close" && strings.HasPrefix(handler.name, "ui.") {
						c.fault = badPress
					}
				} else if callee.name == "ui.button" && !d.common && c.fault == "" {
					c.fault = noPress
					if c.id != "" {
						c.fault = fmt.Sprintf("%q: %s", c.id, noPress)
					}
				}
			}
			name, ui := strings.CutPrefix(callee.name, "ui.")
			if ui && actingPageCall(name) || slices.Contains(actionCalls, callee.name) || callee.name == "give_experience" {
				c.fault = callee.name + ": " + outsideAction
			}
			if c.fault != "" {
				out = append(out, fmt.Sprintf("%s/%s: %s", mod, c.pos, c.fault))
			}
			walk(callee)
		}
	}
	for _, p := range pages {
		walk(drawName{p.fn.Position().Filename(), p.fn.Name()})
	}
	return out
}
