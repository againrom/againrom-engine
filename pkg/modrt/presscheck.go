package modrt

import (
	"fmt"
	"slices"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// pressRefs is what the files of a mod say about the functions a button of a
// map page may name: an order names one by its file and its name.
type pressRefs struct {
	functions map[drawName]*starlark.Function
	uses      map[drawName][]string
	// values is the uses that hand a name on, not only call it.
	values map[drawName][]string
	names  map[drawName][]drawCall
}

// read notes every name the functions and the values of a file use.
func (r *pressRefs) read(rel string, f *syntax.File) {
	if r.uses == nil {
		r.functions, r.uses, r.values = map[drawName]*starlark.Function{}, map[drawName][]string{}, map[drawName][]string{}
	}
	for _, stmt := range f.Stmts {
		key, own := drawName{file: rel}, map[string]bool{}
		switch v := stmt.(type) {
		case *syntax.DefStmt:
			key.name = v.Name.Name
			for _, p := range v.Params {
				if id, ok := p.(*syntax.Ident); ok {
					own[id.Name] = true
				}
			}
		case *syntax.AssignStmt:
			if id, ok := v.LHS.(*syntax.Ident); ok {
				key.name = id.Name
			}
		}
		if key.name == "" {
			continue
		}
		own[key.name] = true
		skip, noValue := map[syntax.Expr]bool{}, map[syntax.Expr]bool{}
		syntax.Walk(stmt, func(node syntax.Node) bool {
			if x, ok := node.(syntax.Expr); ok && skip[x] {
				return false
			}
			switch x := node.(type) {
			case *syntax.DotExpr:
				skip[x.Name] = true
				if name := pageCallee(x); ordered(name) && !slices.Contains(r.uses[key], name) {
					r.uses[key] = append(r.uses[key], name)
				}
			case *syntax.BinaryExpr:
				if x.Op == syntax.EQ {
					skip[x.X] = true
				}
			case *syntax.AssignStmt:
				noValue[x.LHS] = true
			case *syntax.CallExpr:
				noValue[x.Fn] = true
				if pageCallee(x.Fn) == "ui.open" {
					for _, arg := range x.Args {
						skip[arg] = true
					}
				}
			case *syntax.Ident:
				if !own[x.Name] && !slices.Contains(r.uses[key], x.Name) {
					r.uses[key] = append(r.uses[key], x.Name)
				}
				if !own[x.Name] && !noValue[x] && !slices.Contains(r.values[key], x.Name) {
					r.values[key] = append(r.values[key], x.Name)
				}
			}
			return true
		})
	}
}

func (r *pressRefs) hold(rel string, globals starlark.StringDict) {
	for _, v := range globals {
		if fn, ok := v.(*starlark.Function); ok && fn.Position().Filename() == rel {
			r.functions[drawName{rel, fn.Name()}] = fn
		}
	}
}

// noteName keeps a shown name a function reads. Only a press that acts on a map
// refuses it, and which one does is known when every file is read.
func (r *pressRefs) noteName(key drawName, x *syntax.DotExpr, source string) {
	if x.Name.Name != "name" && (x.Name.Name != "lines" || source != "item") {
		return
	}
	if err := shownNameIn(source, stepPress); err != nil {
		if r.names == nil {
			r.names = map[drawName][]drawCall{}
		}
		r.names[key] = append(r.names[key], drawCall{name: "name", pos: x.Name.NamePos, id: err.Error()})
	}
}

// reach is from and every function and value of the mod it may come to.
func (s *scriptLimits) reach(from drawName) map[drawName]bool {
	seen := map[drawName]bool{}
	next := []drawName{s.draw.target(from)}
	for len(next) > 0 {
		key := next[len(next)-1]
		next = next[:len(next)-1]
		if seen[key] {
			continue
		}
		seen[key] = true
		for _, name := range s.draw.press.uses[key] {
			if call, _ := s.draw.resolve(key, name); call == "" && strings.HasPrefix(name, "ui.") {
				continue // the script binds ui itself
			}
			next = append(next, s.draw.target(drawName{key.file, name}))
		}
	}
	return seen
}

// acts reports that a function may come to a call that changes the game.
func (s *scriptLimits) acts(from drawName) bool {
	for key := range s.reach(from) {
		if ordered(s.draw.builtin(key)) {
			return true
		}
	}
	return false
}

// pressed is the functions the buttons of a map page may run that act. Where a
// helper takes its handler as a value, it may be any function that fits a button
// and that the page, or what it comes to, hands on as a value: an argument, a
// default, an element, a returned or an assigned name. A function that is only
// called is none, or an order could run a helper past its price. A line of the
// map has no button.
func (s *scriptLimits) pressed(place string, fill *starlark.Function) map[drawName]*starlark.Function {
	if pressPlace(place) != inMapPress || place == "hud" {
		return nil
	}
	out := map[drawName]*starlark.Function{}
	add := func(key drawName) bool {
		fn := s.draw.press.functions[key]
		if requiredParams(fn, 1) && s.acts(key) {
			out[key] = fn
		}
		return fn != nil
	}
	reached, dynamic := s.reach(drawName{fill.Position().Filename(), fill.Name()}), false
	for key := range reached {
		for _, c := range s.draw.calls[key] {
			callee := s.draw.target(drawName{key.file, c.name}).name
			switch {
			case c.supplied:
				handler := s.draw.target(drawName{key.file, c.handler})
				dynamic = !add(handler) && handler.name != "ui.close" || dynamic
			case callee == "ui.button" || callee == "ui.list":
				add(s.draw.common)
			}
		}
	}
	if dynamic {
		for key := range reached {
			for _, name := range s.draw.press.values[key] {
				add(s.draw.target(drawName{key.file, name}))
			}
		}
	}
	return out
}

// pressNames warns of each shown name read on the way of a press that acts on
// a map: the step refuses it.
func (s *scriptLimits) pressNames(mod string) (out []pageItem) {
	reached := map[drawName]bool{}
	for _, p := range s.pages {
		for handler := range s.pressed(p.entry.Place, p.fn) {
			for key := range s.reach(handler) {
				reached[key] = true
			}
		}
	}
	for _, key := range s.draw.order {
		if !reached[key] {
			continue
		}
		for _, c := range s.draw.press.names[key] {
			out = append(out, pageItem{source: fmt.Sprintf("%s/%s", mod, c.pos), field: c.name, name: c.id})
		}
	}
	return out
}
