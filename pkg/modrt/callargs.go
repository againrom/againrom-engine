package modrt

import (
	"fmt"
	"slices"
	"strings"

	"go.starlark.net/syntax"
)

// callShape lists the arguments of a call. params names the parameters that
// take a positional argument: "x?" is optional, "=x" takes no name and "*x"
// takes any number. keywords names the optional parameters given by name only.
type callShape struct {
	params   string
	keywords string
}

type shapeParam struct {
	name                     string
	optional, positionalOnly bool
}

func (s callShape) parts() (params []shapeParam, unlimited bool) {
	for _, word := range strings.Fields(s.params) {
		if strings.HasPrefix(word, "*") {
			unlimited = true
			continue
		}
		name, positionalOnly := strings.CutPrefix(word, "=")
		name, optional := strings.CutSuffix(name, "?")
		params = append(params, shapeParam{name, optional, positionalOnly})
	}
	return
}

// argCount is what a call says before the script check rewrites its
// expressions: the callee and the count of the arguments.
type argCount struct {
	callee string
	pos    int
	names  []string
	noUnit bool
}

func countArgs(x *syntax.CallExpr) argCount {
	w := argCount{callee: pageCallee(x.Fn)}
	for i, arg := range x.Args {
		if pair, ok := arg.(*syntax.BinaryExpr); ok && pair.Op == syntax.EQ {
			if id, ok := pair.X.(*syntax.Ident); ok {
				w.names = append(w.names, id.Name)
			}
			continue
		}
		if id, ok := arg.(*syntax.Ident); ok && i == 0 {
			w.noUnit = id.Name == "None"
		}
		w.pos++
	}
	return w
}

// fault says why the count of the arguments cannot fit the call. The script
// check refuses *args and **kwargs before a call is judged.
func (s callShape) fault(call string, w argCount) string {
	pos, names := w.pos, w.names
	params, unlimited := s.parts()
	if !unlimited {
		most, all := len(params), len(params)+len(strings.Fields(s.keywords))
		if pos > most {
			return fmt.Sprintf("%s: too many arguments: at most %d, here %d", call, most, pos)
		}
		if given := pos + len(names); given > all {
			return fmt.Sprintf("%s: too many arguments: at most %d, here %d", call, all, given)
		}
	}
	least, short := 0, false
	var missing []string
	for i, p := range params {
		if p.optional {
			continue
		}
		least++
		switch {
		case i < pos:
		case p.positionalOnly:
			short = true
		case !slices.Contains(names, p.name):
			missing = append(missing, p.name)
		}
	}
	if short {
		return fmt.Sprintf("%s: too few arguments: at least %d without a name, here %d", call, least, pos)
	}
	if len(missing) != 0 {
		return fmt.Sprintf("%s: too few arguments: none for %s", call, strings.Join(missing, ", "))
	}
	return ""
}

// callShapes is the argument shape of every call in callRules.
var callShapes = func() map[string]callShape {
	shapes := map[string]callShape{
		"find_item":       {"name tier? material?", ""},
		"item_rows":       {"slot?", ""},
		"item_tiers":      {"row?", ""},
		"item_materials":  {"row? tier?", ""},
		"enchant_choices": {"item replace?", ""},
		"enchanted":       {"item effect amount replace?", ""},
		"count_item":      {"=unit =name", ""},
		"len":             {"=x", ""},
		"range":           {"=start =stop? =step?", ""},
		"sorted":          {"=iterable", ""},
		"min":             {"=value *more", ""},
		"max":             {"=value *more", ""},
		"fail":            {"=msg *more", ""},
		"ui.window":       {"=title *rows", ""},
		"ui.room":         {"*panels", "commands? background? pack? book?"},
		"ui.panel":        {"=at =size *rows", "tip?"},
		"ui.row":          {"=row *rows", "tip?"},
		"ui.tabs":         {"=id =page *pages", "tip?"},
		"ui.page":         {"=label *rows", "tip?"},
		"ui.button":       {"id label line? tip? style?", "on_press? icon? state? setting? off?"},
		// The short form says itself what stands past its places.
		"ui.icon":         {"id label *more", "icon? line? tip? on_press? state? setting? off?"},
		"spawn_unit":      {"name x y owner? tier?", ""},
		"cell":            {"x y who?", ""},
		"get_players":     {"", ""},
		"get_relation":    {"a b", ""},
		"set_relation":    {"a b relation", ""},
		"chance":          {"percent", ""},
		"ui.message":      {"text", ""},
		"ui.float_text":   {"=unit =text *parts", "color? side? speed?"},
		"ui.entry":        {"place caption fill hero? key? tip? at? town? style?", ""},
		"ui.hud":          {"fill", ""},
		"pay":             {"sum", ""},
		"modify_skill":    {"unit skill amount", ""},
		"modify_stat":     {"unit stat amount", ""},
		"modify_hp":       {"unit amount", ""},
		"modify_mana":     {"unit amount", ""},
		"modify_gold":     {"unit amount", ""},
		"give_item":       {"unit name", ""},
		"refuse":          {"reason", ""},
		"give_experience": {"to amount skill?", ""},
		"enchant_item":    {"unit item effect amount replace?", ""},
		"set_state":       {"name value hero?", ""},
		"modify_state":    {"name amount hero?", ""},
		"set_setting":     {"name value hero?", ""},
		"current_action":  {"=event", ""},
		"change":          {"=key =value =answer", ""},
	}
	for name, n := range pageArity {
		key := name
		if key != "tr" {
			key = "ui." + key
		}
		if key == "ui.button" {
			continue
		}
		tokens := make([]string, n)
		for i := range tokens {
			tokens[i] = "=x"
		}
		keywords := ""
		if takesHint(name) {
			keywords = "tip?"
			if name == "list" {
				keywords += " rows? on_press?"
			}
		}
		shapes[key] = callShape{strings.Join(tokens, " "), keywords}
	}
	return shapes
}()

// defShape is the shape of a function of the mod. The script check refuses
// *args, **kwargs and a bare *, so a parameter is a name with or without a
// default.
func defShape(d *syntax.DefStmt) callShape {
	var params []string
	for _, p := range d.Params {
		switch v := p.(type) {
		case *syntax.Ident:
			params = append(params, v.Name)
		case *syntax.BinaryExpr:
			if id, ok := v.X.(*syntax.Ident); ok {
				params = append(params, id.Name+"?")
			}
		}
	}
	return callShape{params: strings.Join(params, " ")}
}

// collectBinding adds the names that an assignment or a loop binds.
func collectBinding(x syntax.Expr, names map[string]bool) {
	switch v := x.(type) {
	case *syntax.Ident:
		names[v.Name] = true
	case *syntax.TupleExpr:
		for _, item := range v.List {
			collectBinding(item, names)
		}
	case *syntax.ParenExpr:
		collectBinding(v.X, names)
	}
}

// argFault judges a call written in the function key. A callee that the
// function binds itself, or that is no built-in and no function of the mod,
// cannot be told by reading.
func (d *drawChecks) argFault(key drawName, w argCount) string {
	var name string
	if member, ok := strings.CutPrefix(w.callee, "ui."); ok {
		ui := drawName{key.file, "ui"}
		_, assigned := d.handlers[ui]
		_, aliased := d.aliases[ui]
		if d.bound[key]["ui"] || assigned || aliased {
			return ""
		}
		name = "ui." + member
	} else {
		if w.callee == "" || d.bound[key][w.callee] {
			return ""
		}
		target := d.target(drawName{key.file, w.callee})
		if shape, ok := d.own[target]; ok {
			return shape.fault(target.name, w)
		}
		name = d.builtin(target)
	}
	// A text above no unit is dropped before its arguments are counted.
	if name == "ui.float_text" && w.noUnit {
		return ""
	}
	if shape, ok := callShapes[name]; ok {
		return shape.fault(name, w)
	}
	return ""
}
