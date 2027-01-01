package modrt

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strconv"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"

	"againrom/pkg/mod"
	"againrom/pkg/rules"
)

type scriptLimits struct {
	pages        []registration
	draw         drawChecks
	depth, bytes int
	decl, memory []mod.Setting
	files        []mod.ScriptFile
	declarations map[string]int
	writes       map[*syntax.DotExpr]bool
}

const collectionLimit = 2048

// noneFieldNames are the names of an event field that is none in a source check
// but holds an object in play.
var noneFieldNames = map[string][]string{"item": itemNames}

func (l *scriptLimits) check(f *syntax.File) error {
	l.writes = map[*syntax.DotExpr]bool{}
	fields := map[string]bool{"data": true, "rules": true, "add": true, "settings": true}
	for _, name := range pageCalls {
		fields[name] = true
	}
	for _, name := range []string{"unit", "kills", "stage", "place", "view", "index", "local", "get", "items", "book", "gold", "seconds", "passable", "free"} {
		fields[name] = true
	}
	for _, name := range FieldNames() {
		fields[name] = true
	}
	for _, names := range [][]string{unitNames, itemNames, spellNames, statNames, skillNames, playerNames, hireNames, (&enchantValue{}).AttrNames(), attackFields(rules.CastAttack{}).AttrNames()} {
		for _, name := range names {
			fields[name] = true
		}
	}
	for _, spec := range events {
		for name, v := range spec.input(rules.Event{}, nil) {
			fields[name] = true
			if obj, ok := v.(starlark.HasAttrs); ok {
				for _, n := range obj.AttrNames() {
					fields[n] = true
				}
			}
		}
	}
	var err error
	var handler *syntax.DefStmt
	var param string
	var input starlark.StringDict
	var aliases map[string]string
	fieldOf := func(expr syntax.Expr) string {
		for {
			x, ok := expr.(*syntax.ParenExpr)
			if !ok {
				break
			}
			expr = x.X
		}
		switch x := expr.(type) {
		case *syntax.Ident:
			return aliases[x.Name]
		case *syntax.DotExpr:
			if x.Name.Name == "state" {
				return "state"
			}
			if id, ok := x.X.(*syntax.Ident); ok && handler != nil && id.Name == param {
				return x.Name.Name
			}
		}
		return ""
	}
	if l.depth == 1 {
		l.declarations = map[string]int{}
	}
	names := map[*syntax.Ident]bool{}
	depth := 0
	syntax.Walk(f, func(node syntax.Node) bool {
		if node == nil {
			if depth == 2 {
				handler = nil
				aliases = nil
			}
			depth--
			return false
		}
		if err != nil {
			return false
		}
		depth++
		bad := func(reason string) { err = syntax.Error{Pos: syntax.Start(node), Msg: reason} }
		if depth > 128 {
			bad("script expression too deep")
			return false
		}
		switch x := node.(type) {
		case *syntax.LambdaExpr:
			bad("use a named function at the top level")
		case *syntax.DefStmt:
			aliases = map[string]string{}
			if depth != 2 {
				bad("define helpers at the top level")
			} else if len(x.Params) == 1 {
				if spec, known := eventByName(x.Name.Name); known {
					if id, ok := x.Params[0].(*syntax.Ident); ok {
						handler, param, input = x, id.Name, spec.input(rules.Event{}, nil)
					}
				}
			}
		case *syntax.Literal:
			switch x.Token {
			case syntax.STRING:
			case syntax.INT:
				if _, ok := x.Value.(int64); !ok {
					bad("integer outside signed 64-bit range")
				}
			default:
				bad("expected an integer or string")
			}
		case *syntax.ForStmt:
			if id, ok := x.Vars.(*syntax.Ident); ok {
				delete(aliases, id.Name)
			} else if _, pair := x.Vars.(*syntax.TupleExpr); pair {
				bad("use one loop variable")
			}
		case *syntax.ForClause:
			if _, pair := x.Vars.(*syntax.TupleExpr); pair {
				bad("use one loop variable")
			}
		case *syntax.AssignStmt:
			if x.Op != syntax.EQ {
				bad("use plain assignment")
			}
			switch dst := x.LHS.(type) {
			case *syntax.Ident:
				if l.depth == 1 && depth == 2 {
					l.declarations[dst.Name] = int(dst.NamePos.Line)
				}
				if aliases != nil {
					if depth == 3 {
						aliases[dst.Name] = fieldOf(x.RHS)
					} else {
						delete(aliases, dst.Name)
					}
				}
			case *syntax.DotExpr:
				if fieldByName(dst.Name.Name) == nil || handler != nil {
					bad("event inputs are read-only")
				}
				l.writes[dst] = true
			case *syntax.TupleExpr, *syntax.ListExpr, *syntax.ParenExpr:
				bad("assign a name or game rule; to take a pair apart write p = f(), then a = p[0] and b = p[1]")
			default:
				bad("assign a name or game rule; an item of a list or dictionary cannot be assigned, so build a new one with a comprehension")
			}
		case *syntax.Ident:
			if !names[x] && starlark.Universe.Has(x.Name) && !eventEnv.Has(x.Name) {
				bad("unavailable name " + x.Name)
			}
		case *syntax.DotExpr:
			names[x.Name] = true
			name := x.Name.Name
			if id, ok := x.X.(*syntax.Ident); ok && handler != nil && id.Name == param && name != "settings" && !input.Has(name) {
				bad("unknown event field " + name)
			}
			setting := slices.ContainsFunc(l.decl, func(v mod.Setting) bool { return v.Key == name })
			parent, _ := x.X.(*syntax.DotExpr)
			memory := slices.ContainsFunc(l.memory, func(v mod.Setting) bool { return v.Key == name })
			field := fieldOf(x.X)
			if field == "state" && !memory {
				bad("unknown state " + name)
			} else if parent != nil && parent.Name.Name == "settings" && !setting || !fields[name] && !setting && !memory {
				bad("unknown field " + name)
			}
			if handler != nil && field != "" && field != "state" {
				names := noneFieldNames[field]
				if obj, ok := input[field].(starlark.HasAttrs); ok {
					names = obj.AttrNames()
				}
				if field == "settings" {
					if !setting {
						bad("unknown setting " + name)
					}
				} else if !slices.Contains(names, name) {
					bad("unknown field " + name)
				}
			}
		case *syntax.BinaryExpr:
			switch x.Op {
			case syntax.AND, syntax.OR, syntax.EQ:
			default:
				if !eventEnv.Has(opName(x.Op)) {
					bad("unsupported operator " + x.Op.String())
				}
			}
		case *syntax.UnaryExpr:
			if x.Op == syntax.STAR || x.Op == syntax.STARSTAR {
				bad("use positional arguments")
			}
		case *syntax.TupleExpr:
			if len(x.List) != 2 {
				bad("write a pair of values. In on_cast, return (spell_id, target_id) or an attack's pick unchanged. In on_walk_cast, return (spell_id, target_id) without lead")
			}
		case *syntax.SliceExpr:
			bad("use a list and a single index")
		case *syntax.ListExpr:
			if len(x.List) > collectionLimit {
				bad("list too long")
			}
		case *syntax.DictExpr:
			if len(x.List) > collectionLimit {
				bad("dictionary too long")
			}
		case *syntax.Comprehension:
			loops := 0
			for _, c := range x.Clauses {
				if _, ok := c.(*syntax.ForClause); ok {
					loops++
				}
			}
			if loops > 1 {
				bad("use one loop per comprehension")
			}
		}
		return err == nil
	})
	if err == nil {
		err = l.draw.read(f, l.depth == 1)
	}
	return err
}

func opName(op syntax.Token) string { return "@" + op.String() }

func (l *scriptLimits) guard(x syntax.Expr) syntax.Expr {
	at := syntax.Start(x)
	call := func(name string, args ...syntax.Expr) syntax.Expr {
		return &syntax.CallExpr{Fn: &syntax.Ident{Name: name, NamePos: at}, Lparen: at, Args: args, Rparen: at}
	}
	if l.draw.invalidPress[x] {
		return call("fail", &syntax.Literal{Token: syntax.STRING, TokenPos: at, Raw: strconv.Quote(badPress), Value: badPress})
	}
	items := func(list []syntax.Expr) {
		for i, a := range list {
			list[i] = call("@item", a)
		}
	}
	switch e := x.(type) {
	case *syntax.BinaryExpr:
		if name := opName(e.Op); eventEnv.Has(name) {
			return call(name, e.X, e.Y)
		}
	case *syntax.UnaryExpr:
		if e.Op != syntax.NOT {
			return call(opName(e.Op), e.X)
		}
	case *syntax.DotExpr:
		if !l.writes[e] {
			return call("@field", e.X, &syntax.Literal{Token: syntax.STRING, TokenPos: e.Name.NamePos, Raw: strconv.Quote(e.Name.Name), Value: e.Name.Name})
		}
	case *syntax.DictEntry:
		e.Key = call("@key", e.Key)
	case *syntax.IndexExpr:
		e.Y = call("@index", e.Y)
	case *syntax.TupleExpr:
		items(e.List)
	case *syntax.ListExpr:
		items(e.List)
	case *syntax.Comprehension:
		if !e.Curly {
			e.Body = call("@item", e.Body)
		}
	}
	return x
}

type scriptBudget struct {
	steps     uint64
	remaining int
}

func limitThread(t *starlark.Thread, steps uint64) {
	t.SetMaxExecutionSteps(steps + 1)
	t.SetLocal("budget", &scriptBudget{steps, 256 << 10})
}

func charge(t *starlark.Thread, n, size int) error {
	b := t.Local("budget").(*scriptBudget)
	b.remaining -= size
	if b.remaining < 0 {
		return errors.New("temporary data limit exceeded")
	}
	t.Steps += uint64(n)
	if t.Steps > b.steps {
		return errors.New("too many steps")
	}
	return nil
}

// notIntegers refuses arithmetic on other values and says what to write.
func notIntegers(op syntax.Token, a starlark.Tuple) error {
	lists := 0
	for _, v := range a {
		switch v.(type) {
		case starlark.String:
			return errors.New("arithmetic needs integers; texts are not joined: put the number in the text with tr(\"Gold: {n}\", \"...\", n=gold), or show two rows")
		case *starlark.List, starlark.Tuple:
			lists++
		}
	}
	if op == syntax.PLUS && lists == 2 {
		return errors.New("arithmetic needs integers; to join lists a and b write [a[i] if i < len(a) else b[i - len(a)] for i in range(len(a) + len(b))]")
	}
	return errors.New("arithmetic needs integers")
}

func scalar(v starlark.Value) bool {
	switch v.(type) {
	case starlark.Int, starlark.String, starlark.Bool, starlark.NoneType:
		return true
	}
	return false
}

var actionCalls = []string{"pay", "modify_skill", "modify_stat", "modify_hp", "modify_mana", "modify_gold", "give_item", "take_item", "enchant_item", "spawn_unit", "remove_unit", "deal_damage", "cast_spell", "order_unit", "set_relation", "set_hire", "modify_hire", "remove_hire", "chance", "refuse", "set_state", "modify_state", "set_setting"}

var eventEnv = func() starlark.StringDict {
	env := starlark.StringDict{}
	ui := starlark.StringDict{}
	for _, name := range pageCalls {
		ui[name] = starlark.NewBuiltin(name, pageCall)
	}
	env["ui"] = record(ui)
	for _, name := range actionCalls {
		env[name] = starlark.NewBuiltin(name, actCall)
	}
	env["give_experience"] = starlark.NewBuiltin("give_experience", experienceMethod)
	env["current_action"] = starlark.NewBuiltin("current_action", experienceMethod)
	for _, name := range []string{"find_item", "item_rows", "item_tiers", "item_materials"} {
		env[name] = starlark.NewBuiltin(name, catalogueCall)
	}
	for _, name := range []string{"enchant_choices", "enchanted"} {
		env[name] = starlark.NewBuiltin(name, enchantCall)
	}
	for _, name := range []string{"count_item", "has_room"} {
		env[name] = starlark.NewBuiltin(name, packCall)
	}
	env["cell"] = starlark.NewBuiltin("cell", cellCall)
	env["get_units"] = starlark.NewBuiltin("get_units", unitsCall)
	for _, name := range []string{"get_players", "get_relation"} {
		env[name] = starlark.NewBuiltin(name, playerCall)
	}
	env["get_hires"] = starlark.NewBuiltin("get_hires", getHires)
	env["print"] = starlark.NewBuiltin("print", printCall)
	env["tr"] = starlark.NewBuiltin("tr", pageCall)
	for _, name := range []string{"True", "False", "None", "len"} {
		env[name] = starlark.Universe[name]
	}
	for _, name := range []string{"change", "@field", "@key", "@index", "@item", "range", "sorted", "min", "max", "fail"} {
		env[name] = starlark.NewBuiltin(name, limitedCall)
	}
	for _, op := range []syntax.Token{syntax.PLUS, syntax.MINUS, syntax.STAR, syntax.SLASHSLASH, syntax.PERCENT, syntax.TILDE, syntax.LT, syntax.GT, syntax.LE, syntax.GE, syntax.EQL, syntax.NEQ} {
		name := opName(op)
		env[name] = starlark.NewBuiltin(name, func(t *starlark.Thread, _ *starlark.Builtin, a starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
			if op >= syntax.LT && op <= syntax.NEQ {
				if (op == syntax.EQL || op == syntax.NEQ) && (a[0] == starlark.None || a[1] == starlark.None) {
					return starlark.Bool((a[0] == starlark.None && a[1] == starlark.None) == (op == syntax.EQL)), nil
				}
				if op == syntax.EQL || op == syntax.NEQ {
					left, lok := a[0].(*unitRecord)
					right, rok := a[1].(*unitRecord)
					if lok && rok {
						return starlark.Bool((left.unit.ID == right.unit.ID) == (op == syntax.EQL)), nil
					}
				}
				if !scalar(a[0]) || !scalar(a[1]) {
					return nil, errors.New("compare scalar values")
				}
				ok, err := starlark.Compare(op, a[0], a[1])
				return starlark.Bool(ok), err
			}
			for _, v := range a {
				if _, ok := v.(starlark.Int); !ok {
					return nil, notIntegers(op, a)
				}
			}
			var v starlark.Value
			var err error
			if len(a) == 1 {
				v, err = starlark.Unary(op, a[0])
			} else {
				v, err = starlark.Binary(op, a[0], a[1])
			}
			if err != nil {
				return nil, err
			}
			if _, ok := v.(starlark.Int).Int64(); !ok {
				return nil, errors.New("integer overflow")
			}
			return v, nil
		})
	}
	return env
}()

func limitedCall(t *starlark.Thread, b *starlark.Builtin, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	name := b.Name()
	if len(kw) > 0 || len(a) == 0 {
		return nil, fmt.Errorf("%s needs positional arguments", name)
	}
	switch name {
	case "change":
		if len(a) != 3 {
			return nil, errors.New("change needs a key, a value and an answer")
		}
		if act, _ := t.Local("action").(*action); act != nil {
			if key, ok := starlark.AsString(a[0]); ok {
				if err := act.noteSetting(key, "change"); err != nil {
					return nil, err
				}
			}
		}
		return &changedAnswer{answer: a[2], key: a[0], value: a[1]}, charge(t, 0, 64)
	case "@field":
		switch obj := a[0].(type) {
		case *starlark.Dict:
			if a[1] == starlark.String("get") {
				return obj.Attr("get")
			}
		case *starlarkstruct.Struct, fieldValue, *lateEvent, *gameValue, *dataValue, *rulesValue:
			key := string(a[1].(starlark.String))
			v, err := obj.(starlark.HasAttrs).Attr(key)
			if _, item := obj.(*itemValue); item && key == "lines" && err == nil {
				lines := v.(starlark.Tuple)
				size := len(lines) * 32
				for _, line := range lines {
					size += len(line.(starlark.String))
				}
				if err := charge(t, len(lines), size); err != nil {
					return nil, err
				}
			}
			if err == nil && v == nil {
				err = fmt.Errorf("unknown field %s", key)
			}
			return v, err
		}
		return nil, errors.New("expected a record")
	case "@item":
		return a[0], charge(t, 0, 32)
	case "@index", "@key":
		if !scalar(a[0]) {
			return nil, errors.New("expected a scalar key")
		}
		if name == "@key" {
			return a[0], charge(t, 0, 96)
		}
		return a[0], nil
	case "range":
		for _, v := range a {
			i, err := starlark.AsInt32(v)
			if err != nil || i < -1<<29 || i > 1<<29 {
				return nil, errors.New("range argument too large")
			}
		}
		v, err := starlark.Call(t, starlark.Universe[name], a, nil)
		if err == nil && starlark.Len(v) > collectionLimit {
			return nil, errors.New("range too long")
		}
		return v, err
	case "fail":
		lang, _ := t.Local("lang").(string)
		msg, ok := starlark.AsString(translated(a[0], lang))
		if !ok || len(msg) > 256 {
			return nil, errors.New("fail expects a short string")
		}
		return nil, errors.New(msg)
	}
	var values starlark.Value = a
	if len(a) == 1 {
		values = a[0]
	} else if name == "sorted" {
		return nil, errors.New("sorted needs one argument")
	}
	n := starlark.Len(values)
	if n < 0 || n > collectionLimit {
		return nil, errors.New("expected a short collection")
	}
	cost := n
	if name == "sorted" {
		cost *= 1 + bits.Len(uint(n))
	}
	if err := charge(t, cost, 32*n); err != nil {
		return nil, err
	}
	it := starlark.Iterate(values)
	if it == nil {
		return nil, errors.New("expected an iterable")
	}
	defer it.Done()
	var v starlark.Value
	for it.Next(&v) {
		if !scalar(v) {
			return nil, errors.New("expected scalar values")
		}
	}
	return starlark.Call(t, starlark.Universe[name], a, nil)
}
