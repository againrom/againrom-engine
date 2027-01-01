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
	chance       func(int32) (hit, ok bool)
	live, memory []boundSetting
	settings     map[string]string
	lang         string
	units        modui.Units
	calls        int
	fields       starlark.StringDict
	messages     []string
	texts        eventTexts
	answers      []*pageToken
	open         func(*starlark.Function) string
	notice       string
	// step: the press runs at a step of the game. known and order are of a
	// press at the window, sent when it goes on as that order.
	step, known, sent bool
	order             rules.PressOrder
	refused           rules.Refusal
}

func (a *action) stop(text string) error {
	a.notice = text
	return errors.New(text)
}

// decline stops a call the game refuses. Every machine of a network game
// notes one plain word for it, a page shows the player his own language.
func (a *action) decline(plain string, r rules.Refusal) error {
	if a.event {
		return a.stop(plain)
	}
	if a.step {
		a.refused = r
		return a.stop(r.Word)
	}
	return a.stop(r.Text(a.Word))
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
	rule := callRules[call]
	kind, here := rule.acts, rule.at[callPlaceOf(t)]
	switch {
	case a.event && call == "give_experience":
		// The event itself gives, outside a step too.
		kind = liveAction
	case a.onMap() && here.kind == answered:
		kind = pageAction
	}
	a.calls++
	if a.calls > 64 {
		return nil, errors.New("at most 64 acting calls")
	}
	if here.word != "" {
		return nil, a.decline(here.why, rules.Refusal{Word: here.word})
	}
	if kind == townAction && a.State == nil || kind == liveAction && !a.event && a.store == nil {
		return nil, a.unavailable()
	}
	return a, nil
}

func actCall(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	a, err := acting(t, b.Name())
	if err != nil {
		return nil, err
	}
	if callRules[b.Name()].acts == liveAction {
		return a.writeValue(callPlaceOf(t), b.Name(), args, kw)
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
			return nil, a.decline("gold", rules.Refusal{Word: "mods.act.pay", Sum: sum, Priced: true})
		}
		return starlark.MakeInt64(gold), nil
	case "enchant_item":
		return enchant(t, b.Name(), args, kw, a)
	case "give_item", "take_item":
		return a.changePack(b.Name(), args, kw)
	case "spawn_unit":
		return a.spawnUnit(t, b.Name(), args, kw)
	case "remove_unit":
		return a.removeUnit(b.Name(), args, kw)
	case "deal_damage":
		return a.dealDamage(b.Name(), args, kw)
	case "cast_spell":
		return a.castSpell(b.Name(), args, kw)
	case "order_unit":
		return a.orderUnit(b.Name(), args, kw)
	case "set_relation":
		return a.setRelation(b.Name(), args, kw)
	case "set_hire", "modify_hire", "remove_hire":
		return a.hire(b.Name(), args, kw)
	case "chance":
		var value starlark.Value
		if err := starlark.UnpackArgs(b.Name(), args, kw, "percent", &value); err != nil {
			return nil, err
		}
		if a.chance == nil {
			return nil, a.unavailable()
		}
		if percent, err := starlark.AsInt32(value); err == nil {
			if hit, ok := a.chance(int32(percent)); ok {
				return starlark.Bool(hit), nil
			}
		}
		return nil, errors.New("chance needs a whole percent in 0..100")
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

// mostItems is how many things one give_item or take_item moves.
const mostItems = 1000

// changePack is give_item and take_item: all the things asked for, or none.
func (a *action) changePack(call string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var unit starlark.Value
	var name string
	var many starlark.Value = starlark.MakeInt(1)
	if err := starlark.UnpackArgs(call, args, kw, "unit", &unit, "name", &name, "count?", &many); err != nil {
		return nil, err
	}
	count, err := wholeNumber(call, "count", many)
	if err != nil {
		return nil, err
	}
	if count < 1 || count > mostItems {
		return nil, outOfRange(call, "count", 1, mostItems)
	}
	change, refusal := a.State.GiveItem, rules.Refusal{Word: "mods.act.item"}
	if call == "take_item" {
		change, refusal = a.State.TakeItem, rules.Refusal{Word: "mods.act.pack"}
	}
	if u, ok := unitFromValue(unit); ok {
		if done, err := change(a.target(u.ID), name, uint32(count)); err != nil || done {
			return starlark.None, err
		}
	}
	return nil, a.decline("item", refusal)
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
	u, ok := unitFromValue(unit)
	if ok && u.HP <= 0 {
		return nil, a.decline(fmt.Sprintf("%s: unit %d has fallen and takes no change", strings.TrimPrefix(call, "modify_"), u.ID),
			rules.Refusal{Word: "mods.act.fallen", About: word})
	}
	return nil, a.decline(fmt.Sprintf("%s: unit %d cannot take this change: it has fallen, is off the map, or the result is out of range",
		strings.TrimPrefix(call, "modify_"), u.ID), rules.Refusal{Word: "mods.act.value", About: word})
}
