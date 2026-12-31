package modrt

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.starlark.net/starlark"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

type action struct {
	modui.Press
	event        bool
	store        rules.LiveStore
	live, memory []boundSetting
	settings     map[string]string
	lang         string
	units        modui.Units
	calls        int
	fields       starlark.StringDict
	messages     []string
	answers      []*pageToken
	open         func(*starlark.Function) string
	notice       string
}

func (a *action) stop(text string) error {
	a.notice = text
	return errors.New(text)
}

// decline stops a call the game refuses. Every machine of a network game
// notes one plain word for it, a page shows the player his own language.
func (a *action) decline(plain string, text func() string) error {
	if a.event {
		return a.stop(plain)
	}
	return a.stop(text())
}

type actionKind uint8

const (
	noAction actionKind = iota
	pageAction
	townAction
	liveAction
)

func acting(t *starlark.Thread, call string) (*action, error) {
	if err := callHere(t, call); err != nil {
		return nil, err
	}
	a, _ := t.Local("action").(*action)
	if a == nil {
		return nil, errors.New(outsideAction)
	}
	kind := callRules[call].acts
	if a.event && call == "give_experience" {
		// The event itself gives, outside a step too.
		kind = liveAction
	}
	a.calls++
	if a.calls > 64 {
		return nil, errors.New("at most 64 acting calls")
	}
	if kind == townAction && a.State == nil || kind == liveAction && !a.event && a.store == nil {
		return nil, a.stop(a.Unavailable)
	}
	return a, nil
}

func actCall(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	a, err := acting(t, b.Name())
	if err != nil {
		return nil, err
	}
	if callRules[b.Name()].acts == liveAction {
		return a.writeValue(b.Name(), args, kw)
	}
	switch b.Name() {
	case "pay":
		var value starlark.Value
		if err := starlark.UnpackArgs("pay", args, kw, "sum", &value); err != nil {
			return nil, err
		}
		sum, err := starlark.AsInt32(value)
		if err != nil || sum < 0 {
			return nil, errors.New("pay needs a sum in 0..2147483647")
		}
		gold, ok := a.State.Spend(int(sum))
		if !ok {
			return nil, a.decline("gold", func() string { return fmt.Sprintf(a.Word("mods.act.pay"), sum) })
		}
		return starlark.MakeInt64(gold), nil
	case "enchant_item":
		return enchant(t, b.Name(), args, kw, a)
	case "give_item":
		var unit starlark.Value
		var name string
		if err := starlark.UnpackArgs(b.Name(), args, kw, "unit", &unit, "name", &name); err != nil {
			return nil, err
		}
		u, ok := unitFromValue(unit)
		if ok {
			given, err := a.State.GiveItem(a.target(u.ID), name)
			if err != nil {
				return nil, err
			}
			if given {
				return starlark.None, nil
			}
		}
		return nil, a.decline("item", func() string { return a.Word("mods.act.item") })
	case "spawn_unit":
		return a.spawnUnit(t, b.Name(), args, kw)
	case "set_relation":
		return a.setRelation(b.Name(), args, kw)
	case "refuse":
		var reason starlark.Value
		if err := starlark.UnpackArgs("refuse", args, kw, "reason", &reason); err != nil {
			return nil, err
		}
		text, err := pageLabel(reason, a.lang)
		if err != nil {
			return nil, err
		}
		return nil, a.stop(text)
	}
	return a.modify(b.Name(), args, kw)
}

func (a *action) experience(t *starlark.Thread, start rules.UnitSource) *experienceCall {
	return &experienceCall{fields: a.fields, start: start,
		page: func() modui.Units { return a.State.Units().(modui.Units) },
		admit: func(skill starlark.Value) (int32, error) {
			if _, err := acting(t, "give_experience"); err != nil {
				return 0, err
			}
			if skill == starlark.None {
				return 0, nil
			}
			if word, ok := starlark.AsString(skill); ok {
				field, err := skillField(word)
				return int32(field.Slot), err
			}
			return experienceSlot(skill)
		},
		give: func(rec rules.Recipient, amount int64, slot int32) ([]rules.Gain, error) {
			target := a.target(rec.ID)
			target.Party = rec.Party
			return a.State.GiveExperience(target, amount, slot)
		},
	}
}

func (a *action) target(id uint32) rules.Target {
	to := rules.Target{Recipient: rules.Recipient{ID: id}}
	if a.units != nil {
		to.Member = a.units.Member(id)
	}
	return to
}

func statField(name string) (rules.Field, error) {
	slot := slices.Index(mod.AdjustStats[:], name)
	if slot < 0 {
		return rules.Field{}, fmt.Errorf("unknown stat %q", name)
	}
	return rules.Field{Kind: "stat", Slot: slot}, nil
}

func skillField(name string) (rules.Field, error) {
	for i, names := range mod.AdjustSkills {
		if class := slices.Index(names[:], name); class >= 0 {
			return rules.Field{Kind: "skill", Slot: i + 1, Mage: class == 1}, nil
		}
	}
	return rules.Field{}, fmt.Errorf("unknown skill %q", name)
}

func (a *action) modify(call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var unit, value starlark.Value
	var name string
	field := rules.Field{Kind: strings.TrimPrefix(call, "modify_")}
	params := []any{"unit", &unit}
	if field.Kind == "skill" || field.Kind == "stat" {
		params = append(params, field.Kind, &name)
	}
	if err := starlark.UnpackArgs(call, args, kw, append(params, "amount", &value)...); err != nil {
		return nil, err
	}
	var amount int64
	if err := starlark.AsInt(value, &amount); err != nil {
		return nil, err
	}
	var word string
	switch field.Kind {
	case "skill":
		var err error
		field, err = skillField(name)
		if err != nil {
			return nil, err
		}
		word = "load.mods.skill." + name
	case "stat":
		var err error
		field, err = statField(name)
		if err != nil {
			return nil, err
		}
		word = "mods.room." + name
	case "hp":
		word = "mapdebug.health"
	case "mana", "gold":
		word = "mapdebug." + field.Kind
	}
	if u, ok := unitFromValue(unit); ok {
		if n, ok := a.State.Modify(a.target(u.ID), field, amount); ok {
			return starlark.MakeInt64(n), nil
		}
	}
	return nil, a.decline(strings.TrimPrefix(call, "modify_"), func() string {
		return fmt.Sprintf(a.Word("mods.act.value"), a.Word(word))
	})
}
