package modrt

import (
	"fmt"
	"slices"
	"strings"

	"go.starlark.net/syntax"
)

// callShape lists the arguments of a call. params names the parameters that
// take a positional argument: "x?" is optional, "=x" takes no name and "*x"
// takes any number. keywords names the optional parameters given by name only,
// "*" is any name with a number.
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
	// shown is what each argument plainly is, by position and by name.
	shown []shownKind
}

// shownKind is an argument whose kind the writing tells: kind is a key of
// kindNames, or call is the callee whose result it is.
type shownKind struct {
	at         int
	name       string
	kind, call string
}

func countArgs(x *syntax.CallExpr) argCount {
	w := argCount{callee: pageCallee(x.Fn)}
	for i, arg := range x.Args {
		if pair, ok := arg.(*syntax.BinaryExpr); ok && pair.Op == syntax.EQ {
			if id, ok := pair.X.(*syntax.Ident); ok {
				w.names = append(w.names, id.Name)
				w.show(-1, id.Name, pair.Y)
			}
			continue
		}
		if id, ok := arg.(*syntax.Ident); ok && i == 0 {
			w.noUnit = id.Name == "None"
		}
		w.show(w.pos, "", arg)
		w.pos++
	}
	return w
}

// show keeps what the argument x plainly is. A name or a computed value tells
// nothing and is not kept.
func (w *argCount) show(at int, name string, x syntax.Expr) {
	k := shownKind{at: at, name: name}
	for {
		p, ok := x.(*syntax.ParenExpr)
		if !ok {
			break
		}
		x = p.X
	}
	switch v := x.(type) {
	case *syntax.Literal:
		switch v.Token {
		case syntax.STRING:
			k.kind = "text"
		case syntax.INT:
			k.kind = "number"
		}
	case *syntax.UnaryExpr:
		if lit, ok := v.X.(*syntax.Literal); ok && lit.Token == syntax.INT && v.Op == syntax.MINUS {
			k.kind = "number"
		}
	case *syntax.ListExpr:
		k.kind = "list"
	case *syntax.Comprehension:
		k.kind = "list"
		if v.Curly {
			k.kind = "dict"
		}
	case *syntax.DictExpr:
		k.kind = "dict"
	case *syntax.TupleExpr:
		k.kind = "tuple"
	case *syntax.Ident:
		switch v.Name {
		case "True", "False":
			k.kind = "bool"
		case "None":
			k.kind = "none"
		}
	case *syntax.CallExpr:
		k.call = pageCallee(v.Fn)
	}
	if k.kind != "" || k.call != "" {
		w.shown = append(w.shown, k)
	}
}

var kindNames = map[string]string{
	"text": "a text", "translated": "a tr text", "number": "a number", "list": "a list", "dict": "a dictionary",
	"tuple": "a pair", "bool": "True or False", "none": "None", "row": "a row of a window",
}

// resultKinds are the calls of the game whose result has one kind; a call of ui
// that answers with a row is told by rowResult.
var resultKinds = map[string]string{
	"tr": "translated", "len": "number", "range": "list", "sorted": "list", "get_players": "list", "get_units": "list",
	"enchant_choices": "list", "item_rows": "list", "item_tiers": "list", "item_materials": "list",
}

func rowResult(member string) bool {
	return slices.Contains(rowKinds, member) || slices.Contains([]string{"window", "row", "room", "panel", "tabs", "page", "tip"}, member)
}

// wanted is what an argument may be, and the words for it.
type wanted struct {
	words string
	takes string
}

var (
	wantText   = wanted{"a text", "text translated"}
	wantPart   = wanted{"a text or a number", "text translated number"}
	wantValue  = wanted{"a number or a text", "text translated number bool none"}
	wantNumber = wanted{"a number", "number"}
	wantOwner  = wanted{"a number", "number none"}
	wantName   = wanted{"a name in quotes", "text"}
	wantKind   = wanted{"a word in quotes", "text none"}
	wantNear   = wanted{"a unit or a cell (x, y)", "tuple none"}
	wantPlace  = wanted{"a unit or a cell (x, y)", "tuple"}
	// A unit comes from the event or the view, never from writing.
	wantUnit = wanted{"a unit", "none"}
)

// argKinds is what the arguments of a call may be, by position; rest repeats for
// the places after them. named holds the parameters given by name only.
var argKinds = map[string]struct {
	places []wanted
	rest   wanted
	named  map[string]wanted
}{
	"ui.float_text": {places: []wanted{wantUnit}, rest: wantPart, named: map[string]wanted{"color": wantNumber, "side": wantNumber, "speed": wantNumber}},
	"ui.value":      {places: []wanted{wantText, wantValue}},
	"ui.progress":   {places: []wanted{wantText, wantNumber, wantNumber}},
	"ui.text":       {places: []wanted{wantText}},
	"ui.heading":    {places: []wanted{wantText}},
	"ui.message":    {places: []wanted{wantText}},
	"ui.window":     {places: []wanted{wantText}},
	"tr":            {places: []wanted{wantText, wantText}},
	"refuse":        {places: []wanted{wantText}},
	"fail":          {places: []wanted{wantText}},
	"spawn_unit":    {places: []wanted{wantName, wantNumber, wantNumber, wantOwner, wantOwner}},
	"remove_unit":   {places: []wanted{wantUnit}},
	"deal_damage":   {places: []wanted{wantUnit, wantNumber, wantUnit, wantKind}},
	"cast_spell":    {places: []wanted{wantPlace, wantName, wantPlace, wantOwner}},
	"order_unit":    {places: []wanted{wantUnit, wantName, wantPlace}},
	"get_units":     {places: []wanted{wantNear, wantOwner, wantOwner}},
	"give_item":     {places: []wanted{wantUnit, wantName, wantNumber}},
	"take_item":     {places: []wanted{wantUnit, wantName, wantNumber}},
	"chance":        {places: []wanted{wantNumber}},
	"pay":           {places: []wanted{wantNumber}},
}

// kindFault says which argument of call plainly has a wrong kind. resolve
// answers the built-in a written callee is, "" when reading cannot tell.
func (s callShape) kindFault(call string, w argCount, resolve func(string) string) string {
	rule, ok := argKinds[call]
	if !ok {
		return ""
	}
	params, _ := s.parts()
	for _, k := range w.shown {
		at := k.at
		if at < 0 {
			at = slices.IndexFunc(params, func(p shapeParam) bool { return !p.positionalOnly && p.name == k.name })
		}
		var want wanted
		switch {
		case at < 0:
			want = rule.named[k.name]
			if s.keywords == "*" {
				want = wantNumber
			}
		case at < len(rule.places):
			want = rule.places[at]
		default:
			want = rule.rest
		}
		kind := k.kind
		if k.call != "" {
			switch name := resolve(k.call); {
			case strings.HasPrefix(name, "ui.") && rowResult(name[3:]):
				kind = "row"
			default:
				kind = resultKinds[name]
			}
		}
		if want.words == "" || kind == "" || slices.Contains(strings.Fields(want.takes), kind) {
			continue
		}
		where := k.name
		if k.at >= 0 {
			where = fmt.Sprint(k.at + 1)
		}
		return fmt.Sprintf("%s: argument %s must be %s, here %s", call, where, want.words, kindNames[kind])
	}
	return ""
}

// fault says why the count of the arguments cannot fit the call. The script
// check refuses *args and **kwargs before a call is judged.
func (s callShape) fault(call string, w argCount) string {
	pos, names := w.pos, w.names
	params, unlimited := s.parts()
	if s.keywords == "*" {
		if pos > len(params) {
			return fmt.Sprintf("%s: too many arguments: at most %d, here %d", call, len(params), pos)
		}
	} else if !unlimited {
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
		"has_room":        {"=unit =name", ""},
		"len":             {"=x", ""},
		"print":           {"=value? *more", ""},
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
		"remove_unit":     {"unit", ""},
		"deal_damage":     {"unit amount source? kind?", ""},
		"cast_spell":      {"source spell target power?", ""},
		"order_unit":      {"unit order target?", ""},
		"cell":            {"x y who?", ""},
		"get_players":     {"", ""},
		"get_relation":    {"a b", ""},
		"get_units":       {"near? reach? owner?", ""},
		"set_relation":    {"a b relation", ""},
		"get_hires":       {"", ""},
		"set_hire":        {"id open? level?", ""},
		"modify_hire":     {"id amount", ""},
		"remove_hire":     {"id", ""},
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
		"give_item":       {"unit name count?", ""},
		"take_item":       {"unit name count?", ""},
		"refuse":          {"reason", ""},
		"give_experience": {"to amount skill?", ""},
		"enchant_item":    {"unit item effect amount replace?", ""},
		"set_state":       {"name value hero?", ""},
		"modify_state":    {"name amount hero?", ""},
		"set_setting":     {"name value hero?", ""},
		"current_action":  {"=event", ""},
		"change":          {"=key =value =answer", ""},
		"tr":              {"=key =other?", "*"},
	}
	for name, n := range pageArity {
		key := name
		if key != "tr" {
			key = "ui." + key
		}
		if key == "ui.button" || key == "tr" {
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
	name, own := d.resolve(key, w.callee)
	if own != nil {
		return own.fault(name, w)
	}
	// A text above no unit is dropped before its arguments are counted.
	if name == "ui.float_text" && w.noUnit {
		return ""
	}
	shape, ok := callShapes[name]
	if !ok {
		return ""
	}
	if fault := shape.fault(name, w); fault != "" {
		return fault
	}
	return shape.kindFault(name, w, func(callee string) string {
		name, own := d.resolve(key, callee)
		if own != nil {
			return ""
		}
		return name
	})
}

// resolve is the call that callee written in the function key makes: a built-in
// by its name, or a function of the mod with its shape.
func (d *drawChecks) resolve(key drawName, callee string) (string, *callShape) {
	if member, ok := strings.CutPrefix(callee, "ui."); ok {
		ui := drawName{key.file, "ui"}
		_, assigned := d.handlers[ui]
		_, aliased := d.aliases[ui]
		if d.bound[key]["ui"] || assigned || aliased {
			return "", nil
		}
		return "ui." + member, nil
	}
	if callee == "" || d.bound[key][callee] {
		return "", nil
	}
	target := d.target(drawName{key.file, callee})
	if shape, ok := d.own[target]; ok {
		return target.name, &shape
	}
	return d.builtin(target), nil
}
