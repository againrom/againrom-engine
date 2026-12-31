package modrt

import (
	"fmt"
	"slices"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// shortForm is a call of ui that stands for another one. It has no behaviour
// of its own: the run and the check turn it into the call it stands for, and
// only the messages keep the name the author wrote.
type shortForm struct {
	// call is the call it stands for, places the arguments it takes by place.
	call   string
	places []string
	// sets is the argument the short form gives itself, and its word.
	sets, word string
}

var shortForms = map[string]shortForm{
	"icon": {call: "button", places: []string{"id", "label", "icon"}, sets: "style", word: smallStyle},
}

// shortNames are the names of the short forms, in a fixed order.
func shortNames() []string {
	var out []string
	for name := range shortForms {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// longName is the call a name of ui stands for, the name itself when it is no
// short form.
func longName(name string) string {
	if s, ok := shortForms[strings.TrimPrefix(name, "ui.")]; ok && strings.HasPrefix(name, "ui.") {
		return "ui." + s.call
	}
	return name
}

func (s shortForm) tooMany() string {
	return fmt.Sprintf("takes %s by place and the rest by name", strings.Join(s.places, ", "))
}

func (s shortForm) given() string {
	return fmt.Sprintf("leave out %s=: it is always %q here", s.sets, s.word)
}

// arguments are those of the call the short form stands for, all by name.
func (s shortForm) arguments(a starlark.Tuple, kw []starlark.Tuple) ([]starlark.Tuple, error) {
	if len(a) > len(s.places) {
		return nil, fmt.Errorf("%s", s.tooMany())
	}
	out := []starlark.Tuple{{starlark.String(s.sets), starlark.String(s.word)}}
	for i, v := range a {
		out = append(out, starlark.Tuple{starlark.String(s.places[i]), v})
	}
	for _, pair := range kw {
		if pair[0] == starlark.String(s.sets) {
			return nil, fmt.Errorf("%s", s.given())
		}
		out = append(out, pair)
	}
	return out, nil
}

// long is the written call x as the call it stands for, and why it cannot be
// one. What follows a *list has no place that can be told.
func (s shortForm) long(x *syntax.CallExpr) (out *syntax.CallExpr, fault string) {
	at := syntax.Start(x)
	named := func(name string, v syntax.Expr) syntax.Expr {
		return &syntax.BinaryExpr{X: &syntax.Ident{NamePos: at, Name: name}, OpPos: at, Op: syntax.EQ, Y: v}
	}
	made := *x
	made.Args = []syntax.Expr{named(s.sets, &syntax.Literal{Token: syntax.STRING, TokenPos: at, Raw: fmt.Sprintf("%q", s.word), Value: s.word})}
	for i, arg := range x.Args {
		pair, isPair := arg.(*syntax.BinaryExpr)
		switch {
		case isPair && pair.Op == syntax.EQ:
			if pageCallee(pair.X) == s.sets {
				fault = s.given()
			}
		case spreads(arg) || slices.ContainsFunc(x.Args[:i], spreads):
		case i >= len(s.places):
			fault = s.tooMany()
			continue
		default:
			arg = named(s.places[i], arg)
		}
		made.Args = append(made.Args, arg)
	}
	return &made, fault
}

// spreads reports an argument written *list or **words: what it gives is not
// known from the text.
func spreads(x syntax.Expr) bool {
	v, ok := x.(*syntax.UnaryExpr)
	return ok && (v.Op == syntax.STAR || v.Op == syntax.STARSTAR)
}
