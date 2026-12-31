package modrt

import (
	"fmt"

	"againrom/pkg/modui"
	"againrom/pkg/rules"
	"go.starlark.net/starlark"
)

type choiceValue struct {
	scriptValue
	choice rules.ItemChoice
	page   modui.Units
}

func (*choiceValue) String() string      { return "<choice>" }
func (*choiceValue) Type() string        { return "choice" }
func (*choiceValue) AttrNames() []string { return []string{"word", "name"} }
func (v *choiceValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "word":
		return starlark.String(v.choice.Word), nil
	case "name":
		if err := unnamed(v.page, v.Type()); err != nil {
			return nil, err
		}
		return starlark.String(v.page.ChoiceName(v.choice)), nil
	}
	return nil, nil
}

func catalogueCall(t *starlark.Thread, b *starlark.Builtin, a starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	call := b.Name()
	var name string
	var filter, tier, material starlark.Value
	var args []any
	var axis string
	switch call {
	case "find_item":
		args = []any{"name", &name, "tier?", &tier, "material?", &material}
	case "item_rows":
		axis = "row"
		args = []any{"slot?", &filter}
	case "item_tiers":
		axis = "tier"
		args = []any{"row?", &filter}
	case "item_materials":
		axis = "material"
		args = []any{"row?", &filter, "tier?", &tier}
	}
	if err := starlark.UnpackArgs(call, a, kw, args...); err != nil {
		return nil, err
	}
	var values [3]string
	missing := false
	for i, v := range []starlark.Value{filter, tier, material} {
		if v == nil || v == starlark.None {
			continue
		}
		word, ok := starlark.AsString(v)
		if !ok {
			return nil, fmt.Errorf("%s: expected a word or None", call)
		}
		if word == "" {
			if call != "find_item" {
				return nil, fmt.Errorf("%s: unknown word %q", call, word)
			}
			missing = true
		}
		values[i] = word
	}
	if t.Local("budget") == nil {
		return nil, fmt.Errorf("%s needs an event or window", call)
	}
	if err := charge(t, countSteps, 128); err != nil {
		return nil, err
	}
	source, _ := t.Local("items").(rules.UnitSource)
	var book rules.ItemCatalogue
	var page modui.Units
	if source != nil {
		book = source.Catalogue()
		if t.Local("view") != nil {
			page, _ = source.(modui.Units)
		}
	}
	if call == "find_item" {
		if book == nil || missing {
			return starlark.None, nil
		}
		word := book.FindItem(name, values[1], values[2])
		if word == "" {
			return starlark.None, nil
		}
		return &itemValue{from: source, page: page, ref: rules.ItemRef{Word: word}}, nil
	}
	if book == nil {
		return starlark.Tuple{}, nil
	}
	list, err := book.ItemList(axis, values[0], values[1])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", call, err)
	}
	if err = charge(t, len(list), 80*len(list)); err != nil {
		return nil, err
	}
	out := make(starlark.Tuple, len(list))
	made := make([]choiceValue, len(list))
	for i, entry := range list {
		made[i] = choiceValue{choice: entry, page: page}
		out[i] = &made[i]
	}
	return out, nil
}
