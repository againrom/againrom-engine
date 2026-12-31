package modrt

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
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
	write    *liveWrite
}

// eventRoot is a handler of an event; award marks the one that may pass an
// award on.
type eventRoot struct {
	drawName
	award bool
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
	common       drawName
	order        []drawName
	events       []eventRoot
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
		case "find_item", "enchanted":
			return "item"
		case "enchant_choices", "item_rows", "item_tiers", "item_materials":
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
	}
}

func (d *drawChecks) read(f *syntax.File) error {
	if d.calls == nil {
		d.calls = map[drawName][]drawCall{}
		d.aliases = map[drawName]drawName{}
		d.handlers = map[drawName]bool{}
	}
	constants := map[string]syntax.Expr{}
	literals := map[string]starlark.Value{}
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
			d.handlers[key] = false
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
							if id, ok := loop.Vars.(*syntax.Ident); ok {
								delete(known, id.Name)
							}
						}
					}
				case *syntax.ForStmt:
					sources.bind(x.Vars, x.X)
					if id, ok := x.Vars.(*syntax.Ident); ok {
						delete(known, id.Name)
					}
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
						if depth == 2 {
							known[id.Name] = writeLiteral(x.RHS, known)
						} else {
							delete(known, id.Name)
						}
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
					case "modify_state", "set_state", "set_setting":
						call.write = readWrite(target.name, x, known)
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
					case "enchant_choices":
						word = elementArgument(x, "replace", 1)
					case "enchanted", "enchant_item":
						at := 1
						if target.name == "enchant_item" {
							at++
						}
						word = elementArgument(x, "effect", at)
						d.literal(target.name, elementArgument(x, "replace", at+2))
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

func (w liveWrite) check(call string, fields []rules.LiveField, townOnly bool) string {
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
	case f.Mission && townOnly:
		return fmt.Sprintf("cannot write mission state %q in town", w.name)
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

func (d *drawChecks) errors(mod string, pages []registration, fields []rules.LiveField, items *[]pageItem) []string {
	var out []string
	for _, word := range d.words {
		source := fmt.Sprintf("%s/%s", mod, word.pos)
		var err error
		switch word.name {
		case "modify_stat":
			_, err = statField(word.id)
		case "enchant_choices", "enchanted", "enchant_item", "give_item", "count_item", "find_item", "row", "tier", "material", "slot", "pair", "item", "item kind", "spell", "kind", "type", "name":
			*items = append(*items, pageItem{source, word.name, word.id, word.pair})
		default:
			_, err = skillField(word.id)
		}
		if err != nil {
			out = append(out, fmt.Sprintf("%s: %v", source, err))
		}
	}
	const (
		townFill = 1 << iota
		mapFill
		townPress
		mapPress
		event
		award
		drawing = townFill | mapFill
		inEvent = event | award
	)
	note := func(pos syntax.Position, fault string) {
		if line := fmt.Sprintf("%s/%s: %s", mod, pos, fault); !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	seen := map[drawName]int{}
	var walk func(drawName, int)
	walk = func(key drawName, route int) {
		if seen[key]&route != 0 {
			return
		}
		checked := seen[key]&drawing != 0
		seen[key] |= route
		for _, c := range d.calls[key] {
			callee := d.target(drawName{key.file, c.name})
			if callee.name == "current_action" && route != award {
				note(c.pos, needsAward)
			}
			if route&drawing == 0 {
				if name, ui := strings.CutPrefix(callee.name, "ui."); ui && route&inEvent != 0 && slices.Contains(pageCalls, name) {
					if fault := eventRefusal(name); fault != "" {
						note(c.pos, fault)
					}
				}
				walk(callee, route)
				continue
			}
			if callee.name == "ui.button" || callee.name == "ui.list" {
				handler := d.common
				if c.supplied {
					handler = d.target(drawName{key.file, c.handler})
				}
				if route == townFill {
					walk(handler, townPress)
				} else {
					walk(handler, mapPress)
				}
				if c.supplied {
					fits, known := d.handlers[handler]
					if handler.name == "" || handler.name == "None" || handler.name == "True" || handler.name == "False" || known && !fits || handler.name != "ui.close" && strings.HasPrefix(handler.name, "ui.") {
						c.fault = badPress
					}
				} else if callee.name == "ui.button" && d.common.name == "" && c.fault == "" {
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
			if !checked && c.fault != "" {
				out = append(out, fmt.Sprintf("%s/%s: %s", mod, c.pos, c.fault))
			}
			walk(callee, route)
		}
	}
	for _, p := range pages {
		route := mapFill
		if modui.IsTownPlace(p.entry.Place) {
			route = townFill
		}
		walk(drawName{p.fn.Position().Filename(), p.fn.Name()}, route)
	}
	for _, root := range d.events {
		route := event
		if root.award {
			route = award
		}
		walk(root.drawName, route)
	}
	for _, key := range d.order {
		for _, c := range d.calls[key] {
			if c.write == nil || seen[key]&drawing != 0 {
				continue
			}
			call := d.target(drawName{key.file, c.name}).name
			if fault := c.write.check(call, fields, seen[key] == townPress); fault != "" {
				out = append(out, fmt.Sprintf("%s/%s: %s: %s", mod, c.pos, call, fault))
			}
		}
	}
	return out
}
