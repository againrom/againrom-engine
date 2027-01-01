package modrt

import (
	"fmt"

	"againrom/pkg/rules"
	"go.starlark.net/starlark"
)

type enchantValue struct {
	choiceValue
	value, minimum, limit int64
}

func (*enchantValue) Type() string   { return "enchantment" }
func (*enchantValue) String() string { return "<enchantment>" }
func (*enchantValue) AttrNames() []string {
	return []string{"word", "name", "value", "minimum", "limit"}
}
func (v *enchantValue) Attr(name string) (starlark.Value, error) {
	switch name {
	case "value":
		return starlark.MakeInt64(v.value), nil
	case "minimum":
		return starlark.MakeInt64(v.minimum), nil
	case "limit":
		return starlark.MakeInt64(v.limit), nil
	}
	return v.choiceValue.Attr(name)
}

func enchantCall(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	return enchant(t, b.Name(), args, kw, nil)
}

func enchant(t *starlark.Thread, call string, args starlark.Tuple, kw []starlark.Tuple, act *action) (starlark.Value, error) {
	var unit, item, replace starlark.Value
	var effect string
	var amount int64
	var params []any
	list := call == "enchant_choices"
	if act != nil {
		params = append(params, "unit", &unit)
	}
	params = append(params, "item", &item)
	if !list {
		params = append(params, "effect", &effect, "amount", &amount)
	}
	params = append(params, "replace?", &replace)
	if err := starlark.UnpackArgs(call, args, kw, params...); err != nil {
		return nil, err
	}
	v, ok := item.(*itemValue)
	if !ok {
		return nil, fmt.Errorf("%s: expected an item", call)
	}
	u, isUnit := unitFromValue(unit)
	if act != nil && !isUnit {
		return nil, fmt.Errorf("%s: expected a unit", call)
	}
	if err := charge(t, countSteps, 128); err != nil {
		return nil, err
	}
	book := v.from.Catalogue()
	kind := func(word string) uint8 {
		if book == nil {
			return 0
		}
		return book.EffectKind(word)
	}
	var wish rules.Enchantment
	if !list {
		if amount < 1 {
			return nil, fmt.Errorf("%s: amount must be at least 1", call)
		}
		wish.Amount, wish.Effect = amount, kind(effect)
		if wish.Effect == 0 {
			return nil, fmt.Errorf("%s: unknown effect %q", call, effect)
		}
	}
	if replace != nil && replace != starlark.None {
		word, ok := starlark.AsString(replace)
		if !ok {
			return nil, fmt.Errorf("%s: replace needs an effect word or None", call)
		}
		wish.Replace = kind(word)
		if wish.Replace == 0 {
			return nil, fmt.Errorf("%s: unknown effect %q", call, word)
		}
	}
	ref := v.ref
	owner, found := v.from.Unit(ref.Unit)
	worn := ref.Worn && ref.Cell == 0 && ref.Change.Effect == 0 && found && owner.HP > 0
	if list {
		if !worn {
			return starlark.Tuple{}, nil
		}
		choices := v.from.EnchantChoices(ref, wish.Replace)
		if err := charge(t, len(choices), 96*len(choices)); err != nil {
			return nil, err
		}
		values := make(starlark.Tuple, len(choices))
		for i, c := range choices {
			values[i] = &enchantValue{
				choiceValue: choiceValue{choice: c.ItemChoice, page: v.page},
				value:       c.Value, minimum: c.Minimum, limit: c.Limit,
			}
		}
		return values, nil
	}
	ref.Change = wish
	if act != nil {
		seen := v.from
		if s, ok := seen.(stateSource); ok {
			seen = s.UnitSource
		}
		if !worn || u.ID != ref.Unit || !act.State.EnchantItem(act.target(u.ID), ref, seen) {
			return nil, act.decline("enchant", rules.Refusal{Word: "mods.act.enchant"})
		}
		return starlark.None, nil
	}
	if worn {
		made := &itemValue{from: v.from, page: v.page, ref: ref}
		if made.numbers().Count == 1 {
			return made, nil
		}
	}
	return starlark.None, nil
}
